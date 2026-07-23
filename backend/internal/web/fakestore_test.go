package web

import (
	"context"
	"sort"
	"sync"
	"time"

	"disbursement/internal/domain"
	"disbursement/internal/store"
)

// fakeStore is an in-memory storeIface implementation for handler tests. It
// mirrors the real store's behavior by reusing the same domain rules, so the
// httptest acceptance tests exercise the handlers + domain without Postgres.
type fakeStore struct {
	mu          sync.Mutex
	usersByID   map[int64]domain.User
	usersByName map[string]domain.User
	requests    map[int64]*domain.Request
	lines       map[int64][]domain.LineItem
	audit       map[int64][]domain.AuditRecord
	threshold   int64
	history     []domain.SettingsHistory
	reqSeq      int64
	lineSeq     int64
	clock       int64 // monotonic tick for deterministic audit ordering
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		usersByID:   map[int64]domain.User{},
		usersByName: map[string]domain.User{},
		requests:    map[int64]*domain.Request{},
		lines:       map[int64][]domain.LineItem{},
		audit:       map[int64][]domain.AuditRecord{},
		threshold:   1_000_000, // 10,000 THB default (FR-014)
	}
}

func (f *fakeStore) addUser(u domain.User) {
	f.usersByID[u.ID] = u
	f.usersByName[u.Username] = u
}

func (f *fakeStore) setThreshold(v int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.threshold = v
}

func (f *fakeStore) tick() time.Time {
	f.clock++
	return time.Unix(f.clock, 0).UTC()
}

func (f *fakeStore) GetUserByUsername(_ context.Context, username string) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.usersByName[username]
	if !ok || !u.Active {
		return domain.User{}, store.ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) GetUserByID(_ context.Context, id int64) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.usersByID[id]
	if !ok {
		return domain.User{}, store.ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) SetUserLocale(_ context.Context, id int64, locale string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.usersByID[id]
	u.Locale = locale
	f.usersByID[id] = u
	f.usersByName[u.Username] = u
	return nil
}

func (f *fakeStore) ListRequestsByRequester(_ context.Context, requesterID int64) ([]domain.Request, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.Request
	for _, r := range f.requests {
		if r.RequesterID == requesterID {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func (f *fakeStore) CreateDraft(_ context.Context, requesterID int64, title, note string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqSeq++
	id := f.reqSeq
	f.requests[id] = &domain.Request{
		ID: id, RequesterID: requesterID, Title: title, Note: note,
		Status: domain.StatusDraft, CreatedAt: f.tick(),
	}
	return id, nil
}

func (f *fakeStore) GetRequest(_ context.Context, id int64) (domain.Request, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.requests[id]
	if !ok {
		return domain.Request{}, store.ErrNotFound
	}
	return *r, nil
}

func (f *fakeStore) ListLineItems(_ context.Context, requestID int64) ([]domain.LineItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.LineItem(nil), f.lines[requestID]...), nil
}

// editableLocked authorizes an owner edit of a draft/rejected request.
func (f *fakeStore) editableLocked(id, ownerID int64) (*domain.Request, error) {
	r, ok := f.requests[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	if r.RequesterID != ownerID {
		return nil, domain.ErrForbidden
	}
	if r.Status != domain.StatusDraft && r.Status != domain.StatusRejected {
		return nil, domain.ErrInvalidTransition
	}
	return r, nil
}

func (f *fakeStore) recomputeLocked(id int64) {
	f.requests[id].TotalSatang = domain.TotalSatang(f.lines[id])
}

func (f *fakeStore) UpdateDraftMeta(_ context.Context, id, ownerID int64, title, note string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, err := f.editableLocked(id, ownerID)
	if err != nil {
		return err
	}
	r.Title = title
	r.Note = note
	return nil
}

func (f *fakeStore) AddLineItem(_ context.Context, requestID, ownerID int64, li domain.LineItem) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.editableLocked(requestID, ownerID); err != nil {
		return err
	}
	f.lineSeq++
	li.ID = f.lineSeq
	li.RequestID = requestID
	f.lines[requestID] = append(f.lines[requestID], li)
	f.recomputeLocked(requestID)
	return nil
}

func (f *fakeStore) DeleteLineItem(_ context.Context, requestID, lineID, ownerID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.editableLocked(requestID, ownerID); err != nil {
		return err
	}
	lines := f.lines[requestID]
	kept := lines[:0:0]
	found := false
	for _, li := range lines {
		if li.ID == lineID {
			found = true
			continue
		}
		kept = append(kept, li)
	}
	if !found {
		return store.ErrNotFound
	}
	f.lines[requestID] = kept
	f.recomputeLocked(requestID)
	return nil
}

func (f *fakeStore) financePoolLocked() []domain.User {
	var pool []domain.User
	for _, u := range f.usersByID {
		if u.Role == domain.RoleFinance && u.Active {
			pool = append(pool, u)
		}
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i].ID < pool[j].ID })
	return pool
}

func (f *fakeStore) appendAuditLocked(reqID, actorID int64, action domain.Action, reason string) {
	name := f.usersByID[actorID].DisplayName
	f.audit[reqID] = append(f.audit[reqID], domain.AuditRecord{
		AuditEntry: domain.AuditEntry{
			RequestID: reqID, ActorID: actorID, Action: action,
			Reason: reason, OccurredAt: f.tick(),
		},
		ActorName: name,
	})
}

func (f *fakeStore) SubmitRequest(_ context.Context, id, ownerID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, err := f.editableLocked(id, ownerID)
	if err != nil {
		return err
	}
	if err := domain.CanSubmit(r.Status, len(f.lines[id])); err != nil {
		return err
	}
	requester := f.usersByID[ownerID]
	var manager *domain.User
	if requester.ManagerID != nil {
		if m, ok := f.usersByID[*requester.ManagerID]; ok {
			manager = &m
		}
	}
	approverID, status, err := domain.ResolveInitialApprover(requester, manager, f.financePoolLocked())
	if err != nil {
		return err
	}
	th := f.threshold
	r.ThresholdSatang = &th
	r.Status = status
	r.CurrentApproverID = &approverID
	if status == domain.StatusSubmitted {
		r.ManagerID = &approverID
	} else {
		r.ManagerID = nil
	}
	now := f.tick()
	r.SubmittedAt = &now
	r.ApprovedAt = nil
	f.appendAuditLocked(id, ownerID, domain.ActionSubmit, "")
	return nil
}

func (f *fakeStore) WithdrawRequest(_ context.Context, id, ownerID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.requests[id]
	if !ok {
		return store.ErrNotFound
	}
	if r.RequesterID != ownerID {
		return domain.ErrForbidden
	}
	if r.Status != domain.StatusSubmitted {
		return domain.ErrInvalidTransition
	}
	r.Status = domain.StatusDraft
	r.CurrentApproverID = nil
	r.ManagerID = nil
	r.ThresholdSatang = nil
	r.SubmittedAt = nil
	f.appendAuditLocked(id, ownerID, domain.ActionWithdraw, "")
	return nil
}

func (f *fakeStore) approvalsLocked(approverID int64) []domain.Request {
	var out []domain.Request
	for _, r := range f.requests {
		if r.CurrentApproverID != nil && *r.CurrentApproverID == approverID &&
			(r.Status == domain.StatusSubmitted || r.Status == domain.StatusAwaitingFinance) {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (f *fakeStore) ListApprovalsFor(_ context.Context, approverID int64) ([]domain.Request, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.approvalsLocked(approverID), nil
}

func (f *fakeStore) CountApprovalsFor(_ context.Context, approverID int64) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.approvalsLocked(approverID)), nil
}

func (f *fakeStore) ApproveRequest(_ context.Context, id, approverID int64) (domain.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.requests[id]
	if !ok {
		return "", store.ErrNotFound
	}
	if r.CurrentApproverID == nil || *r.CurrentApproverID != approverID {
		return "", domain.ErrForbidden
	}
	if err := domain.EnsureNotSelfApproval(approverID, r.RequesterID); err != nil {
		return "", err
	}
	var threshold int64
	if r.ThresholdSatang != nil {
		threshold = *r.ThresholdSatang
	}
	switch r.Status {
	case domain.StatusSubmitted:
		next := domain.NextStatusOnManagerApprove(r.TotalSatang, threshold)
		if next == domain.StatusAwaitingFinance {
			pick, err := domain.FirstFinanceApprover(f.financePoolLocked(), r.RequesterID)
			if err != nil {
				return "", err
			}
			r.CurrentApproverID = &pick
		} else {
			r.CurrentApproverID = nil
			now := f.tick()
			r.ApprovedAt = &now
		}
		r.Status = next
		f.appendAuditLocked(id, approverID, domain.ActionApproveManager, "")
		return next, nil
	case domain.StatusAwaitingFinance:
		r.Status = domain.StatusApproved
		r.CurrentApproverID = nil
		now := f.tick()
		r.ApprovedAt = &now
		f.appendAuditLocked(id, approverID, domain.ActionApproveFinance, "")
		return domain.StatusApproved, nil
	default:
		return "", domain.ErrInvalidTransition
	}
}

func (f *fakeStore) RejectRequest(_ context.Context, id, approverID int64, reason string) error {
	if reason == "" {
		return domain.ErrReasonRequired
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.requests[id]
	if !ok {
		return store.ErrNotFound
	}
	if r.CurrentApproverID == nil || *r.CurrentApproverID != approverID {
		return domain.ErrForbidden
	}
	if err := domain.EnsureNotSelfApproval(approverID, r.RequesterID); err != nil {
		return err
	}
	if err := domain.CanReject(r.Status); err != nil {
		return err
	}
	r.Status = domain.StatusRejected
	r.CurrentApproverID = nil
	f.appendAuditLocked(id, approverID, domain.ActionReject, reason)
	return nil
}

func (f *fakeStore) MarkPaid(_ context.Context, id, financeID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.requests[id]
	if !ok {
		return store.ErrNotFound
	}
	if r.Status != domain.StatusApproved {
		return domain.ErrInvalidTransition
	}
	r.Status = domain.StatusPaid
	now := f.tick()
	r.PaidAt = &now
	f.appendAuditLocked(id, financeID, domain.ActionMarkPaid, "")
	return nil
}

func (f *fakeStore) CancelRequest(_ context.Context, id, ownerID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.requests[id]
	if !ok {
		return store.ErrNotFound
	}
	if r.RequesterID != ownerID {
		return domain.ErrForbidden
	}
	if r.Status != domain.StatusDraft && r.Status != domain.StatusSubmitted {
		return domain.ErrInvalidTransition
	}
	r.Status = domain.StatusCancelled
	r.CurrentApproverID = nil
	f.appendAuditLocked(id, ownerID, domain.ActionCancel, "")
	return nil
}

func (f *fakeStore) ListPaymentRun(_ context.Context, from, to *time.Time) ([]domain.PaymentRunRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.PaymentRunRow
	for _, r := range f.requests {
		if r.Status != domain.StatusApproved {
			continue
		}
		var approved time.Time
		if r.ApprovedAt != nil {
			approved = *r.ApprovedAt
		}
		if from != nil && approved.Before(*from) {
			continue
		}
		if to != nil && approved.After(*to) {
			continue
		}
		out = append(out, domain.PaymentRunRow{
			RequestID:     r.ID,
			RequesterName: f.usersByID[r.RequesterID].DisplayName,
			Title:         r.Title,
			TotalSatang:   r.TotalSatang,
			ApprovedAt:    approved,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ApprovedAt.Equal(out[j].ApprovedAt) {
			return out[i].RequestID < out[j].RequestID
		}
		return out[i].ApprovedAt.Before(out[j].ApprovedAt)
	})
	return out, nil
}

func (f *fakeStore) ListAuditTrail(_ context.Context, requestID int64) ([]domain.AuditRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.AuditRecord(nil), f.audit[requestID]...), nil
}

// SearchRequests implements the report search over the in-memory data: it
// applies each non-zero filter field and enriches rows with the requester's
// display name, newest first. Visibility scoping stays in the web layer.
func (f *fakeStore) SearchRequests(_ context.Context, filt domain.RequestFilter) ([]domain.ReportRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.ReportRow
	for _, r := range f.requests {
		if filt.Status != "" && r.Status != filt.Status {
			continue
		}
		if filt.Category != "" {
			has := false
			for _, li := range f.lines[r.ID] {
				if li.Category == filt.Category {
					has = true
					break
				}
			}
			if !has {
				continue
			}
		}
		if filt.From != nil && r.CreatedAt.Before(*filt.From) {
			continue
		}
		if filt.To != nil && r.CreatedAt.After(*filt.To) {
			continue
		}
		if filt.Requester != "" && f.usersByID[r.RequesterID].Username != filt.Requester {
			continue
		}
		out = append(out, domain.ReportRow{
			Request:       *r,
			RequesterName: f.usersByID[r.RequesterID].DisplayName,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

// --- Administration (US7) ---------------------------------------------------

func (f *fakeStore) ListUsers(_ context.Context) ([]domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]domain.User, 0, len(f.usersByID))
	for _, u := range f.usersByID {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// managerOfLocked reads a user's manager id for cycle validation.
func (f *fakeStore) managerOfLocked(id int64) (*int64, bool) {
	u, ok := f.usersByID[id]
	if !ok {
		return nil, false
	}
	return u.ManagerID, true
}

func (f *fakeStore) CreateUser(_ context.Context, u domain.User) (int64, error) {
	if !u.Role.Valid() {
		return 0, domain.ErrInvalidRole
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.usersByName[u.Username]; exists {
		return 0, domain.ErrUsernameTaken
	}
	if u.ManagerID != nil {
		if err := domain.ValidateManagerChain(0, u.ManagerID, f.managerOfLocked); err != nil {
			return 0, err
		}
	}
	var maxID int64
	for id := range f.usersByID {
		if id > maxID {
			maxID = id
		}
	}
	u.ID = maxID + 1
	f.usersByID[u.ID] = u
	f.usersByName[u.Username] = u
	return u.ID, nil
}

func (f *fakeStore) UpdateUser(_ context.Context, id int64, role domain.Role, managerID *int64, email string, active bool, newPasswordHash string) error {
	if !role.Valid() {
		return domain.ErrInvalidRole
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.usersByID[id]
	if !ok {
		return store.ErrNotFound
	}
	if err := domain.ValidateManagerChain(id, managerID, f.managerOfLocked); err != nil {
		return err
	}
	u.Role = role
	u.ManagerID = managerID
	u.Email = email
	u.Active = active
	if newPasswordHash != "" {
		u.PasswordHash = newPasswordHash
	}
	f.usersByID[id] = u
	f.usersByName[u.Username] = u
	return nil
}

func (f *fakeStore) GetThreshold(_ context.Context) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.threshold, nil
}

func (f *fakeStore) ListSettingsHistory(_ context.Context) ([]domain.SettingsHistory, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := append([]domain.SettingsHistory(nil), f.history...)
	sort.Slice(out, func(i, j int) bool { return out[i].ChangedAt.After(out[j].ChangedAt) })
	return out, nil
}

func (f *fakeStore) UpdateThreshold(_ context.Context, satang, adminID int64) error {
	if satang <= 0 {
		return domain.ErrThresholdInvalid
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.threshold = satang
	by := adminID
	f.history = append(f.history, domain.SettingsHistory{
		ID:              int64(len(f.history) + 1),
		ThresholdSatang: satang,
		ChangedBy:       &by,
		ChangedByName:   f.usersByID[adminID].DisplayName,
		ChangedAt:       f.tick(),
	})
	return nil
}

func (f *fakeStore) ReassignApprover(_ context.Context, requestID, newApproverID, adminID int64, reason string) error {
	if reason == "" {
		return domain.ErrReasonRequired
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.requests[requestID]
	if !ok {
		return store.ErrNotFound
	}
	if r.Status != domain.StatusSubmitted && r.Status != domain.StatusAwaitingFinance {
		return domain.ErrInvalidTransition
	}
	target, ok := f.usersByID[newApproverID]
	if !ok {
		return store.ErrNotFound
	}
	if err := domain.EnsureEligibleApprover(target, r.RequesterID); err != nil {
		return err
	}
	r.CurrentApproverID = &newApproverID
	f.appendAuditLocked(requestID, adminID, domain.ActionAdminReassign, reason)
	return nil
}

func (f *fakeStore) ForceStatus(_ context.Context, requestID int64, target domain.Status, adminID int64, reason string) error {
	if reason == "" {
		return domain.ErrReasonRequired
	}
	if !domain.IsForceable(target) {
		return domain.ErrInvalidTransition
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.requests[requestID]
	if !ok {
		return store.ErrNotFound
	}
	if r.Status == target {
		return domain.ErrInvalidTransition
	}
	r.Status = target
	if target != domain.StatusSubmitted && target != domain.StatusAwaitingFinance {
		r.CurrentApproverID = nil
	}
	if target == domain.StatusApproved && r.ApprovedAt == nil {
		now := f.tick()
		r.ApprovedAt = &now
	}
	if target == domain.StatusPaid && r.PaidAt == nil {
		now := f.tick()
		r.PaidAt = &now
	}
	f.appendAuditLocked(requestID, adminID, domain.ActionAdminOverride, reason)
	return nil
}
