# Claude Rules

## Workflow

1. **Always create a new worktree before starting work.**
   Use the EnterWorktree tool (or `git worktree add`) to create an isolated worktree before making any changes. Never work directly on the main checkout.

2. **Never push to `main` directly.**
   All changes must go through a Pull Request. Create a branch, push it, and open a PR using the `gh` CLI:
   ```bash
   gh pr create --title "<title>" --body "<description>"
   ```
   Direct `git push origin main` (or any push that updates `main` without a PR) is forbidden.