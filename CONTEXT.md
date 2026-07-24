# Disbursement

ระบบเบิกจ่ายภายในบริษัท — พนักงานสร้างคำขอให้บริษัทจ่ายเงิน คำขอไหลผ่าน Manager (และ Finance ถ้ายอดเกินเกณฑ์อนุมัติ) จนกระทั่งจ่ายจริงแล้วปิดจบ ครอบคลุมทั้งการขอคืนเงินที่สำรองจ่ายไปแล้วและการขอเงินเพื่อซื้อของที่ยังไม่ได้จ่าย

## Language

### Core concepts

**DisbursementRequest**:
คำขอที่พนักงานส่งให้บริษัทจ่ายเงิน — ครอบคลุมทั้งขอคืนเงินที่สำรองจ่ายไปแล้ว (เช่น ค่าแท็กซี่) และขอเงินเพื่อซื้อของที่ยังไม่ได้จ่าย (เช่น จอภาพ) ทั้งสองแบบคือสิ่งเดียวกันในระบบนี้ ประกอบด้วย title, note และ RequestLine อย่างน้อยหนึ่งบรรทัด
_Avoid_: Request (คำเดี่ยว ๆ), Claim, Reimbursement, Expense report, Bill, ใบเบิก

**RequestLine**:
หนึ่งบรรทัดใน DisbursementRequest — ระบุสิ่งที่เบิกพร้อมจำนวน (quantity) และราคาต่อหน่วย (unit price); ยอดบรรทัด = จำนวน × ราคาต่อหน่วย และคำนวณโดยระบบเสมอ ผู้ใช้ไม่กรอกยอดเอง
_Avoid_: Item, LineItem, Expense, ExpenseItem

**Category**:
ป้ายกำกับของ RequestLine สำหรับกรองและรายงาน — travel, equipment, entertainment, misc; ติดที่ระดับบรรทัด ไม่ใช่ระดับคำขอ (คำขอเดียวอาจผสมหลายหมวด)
_Avoid_: Type, Group

**ApprovalThreshold**:
ยอดเกณฑ์อนุมัติสองขั้น — คำขอที่**เกิน**เกณฑ์ (strictly greater; ค่าเริ่มต้น 10,000 บาท และ Admin ตั้งค่าได้) ต้องให้ Finance อนุมัติต่อจาก Manager; เท่ากับหรือน้อยกว่าใช้ Manager ขั้นเดียว
_Avoid_: Limit, วงเงิน

### Roles

**Requester**:
พนักงานผู้สร้างและยื่นคำขอ — คนส่วนใหญ่ในระบบเป็น Requester
_Avoid_: Applicant, Claimant, ผู้เบิก (ทับศัพท์ได้ แต่ canonical คือ Requester)

**Manager**:
ผู้อนุมัติคำขอของลูกทีมตามสายบังคับบัญชา (เช่น Bob ของทีม Alice) — ผู้ใช้คนเดียวกันเป็นทั้ง Requester และ Manager ได้ แต่จะอนุมัติคำขอของตนเองไม่ได้
_Avoid_: Approver, Supervisor, หัวหน้า

**Finance**:
ฝ่ายการเงิน (Carol) — อนุมัติคำขอที่เกินเกณฑ์, ยืนยันว่าเงินจ่ายจริงแล้ว (mark paid), และดึงรายงานปิดรอบเดือน
_Avoid_: Accounts, AP team

**Admin**:
ผู้ดูแลระบบ (Dave/IT) — จัดการผู้ใช้, role, สายบังคับบัญชา, ค่าตั้งต่าง ๆ และปลดล็อกคำขอที่ค้าง; ไม่ใช่ผู้อนุมัติใน flow ปกติ
_Avoid_: Superuser, Root

### Lifecycle

**Draft**:
สถานะคำขอที่ยังไม่ยื่น — Requester แก้ไข เพิ่ม ลบบรรทัดได้เต็มที่
_Avoid_: Temp, New

**PendingManagerApproval**:
ยื่นแล้ว รอ Manager ตัดสินใจ — คำขอถูกแก้ไขไม่ได้อีกต่อไป
_Avoid_: Submitted, In review

**PendingFinanceApproval**:
Manager อนุมัติแล้วและยอดเกินเกณฑ์ — รอ Finance อนุมัติขั้นที่สอง
_Avoid_: Pending approval (กำกวม — ต้องระบุขั้นเสมอ)

**Approved**:
อนุมัติครบทุกขั้นแล้ว รอ Finance จ่ายเงินจริง ("ready to pay")
_Avoid_: Completed, Done

**Rejected**:
ถูกปฏิเสธพร้อมเหตุผลบังคับ — เป็นสถานะจบ (terminal); Requester clone เป็น Draft ใหม่ได้ แต่แก้ไขคำขอเดิมไม่ได้
_Avoid_: Declined, Returned, ตีกลับ

**Cancelled**:
Requester ยกเลิกคำขอของตนเอง — ทำได้ทุกสถานะตั้งแต่ Draft จนถึงก่อน Paid; เป็นสถานะจบ
_Avoid_: Void, Deleted, Withdrawn

**Paid**:
Finance ยืนยันว่าเงินออกจากบริษัทแล้ว — terminal ("paid = done"); ไม่มี un-pay/refund ในระบบ การแก้ไขหลังจ่ายทำนอกระบบพร้อมบันทึก audit
_Avoid_: Settled, Closed, Reimbursed

**Approval**:
การตัดสินใจหนึ่งครั้งของ approver หนึ่งคนในหนึ่งขั้น (manager หรือ finance) — อนุมัติหรือปฏิเสธ; การปฏิเสธต้องมีเหตุผลเสมอ และหนึ่งคำขอมิได้มีหลาย Approval ในขั้นเดียวกัน
_Avoid_: Sign-off

**Payment**:
บันทึกเหตุการณ์ที่ Finance mark paid — หนึ่ง Payment ต่อหนึ่งคำขอ ระบุว่าใครยืนยัน เมื่อไหร่ และยอดเท่าไร
_Avoid_: Transaction, Transfer, Payout
