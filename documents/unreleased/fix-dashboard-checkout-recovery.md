# Dashboard checkout recovery

A modified standards clone used to stop a requested dashboard update. The dashboard now stages and verifies a replacement before moving the original checkout into a private dated directory. The review and results screens describe recovery, and History records the backup name. No application repository is moved. The unattended updater and plain installer retain their existing safeguards.

Tests cover modified, staged, ignored and untracked files, a local commit, a feature branch, a clean rerun, failed preparation, an unexpected origin and rollback. A disposable terminal session reproduced the two edited hook files and untracked note from an earlier installation. After updating, those files remained in the backup and the installed checkout was clean on main. To resume development, open the saved checkout. Backups may contain private files and should stay local.
