# Storage and cleanup previews

[Implementation plan](plan.md) · [Requirements](../../specs/system-page/requirements/database-cleanup.md)

The first two images are current Chromium fixture captures. The remaining images are static browser-rendered proposals. Light and dark themes differ between captures. The original issue also included two competing estimates on the same screen. The proposal shows only the current analysis.

Baseline sizes reflect the December 17 investigation. Details uses illustrative logical measurements for a build without physical page attribution. The database, backup, WAL and recovery values are separate. Every proposed estimate, task count, free-space check, timestamp label and cleanup result is illustrative. A new backup can increase total disk use even after a successful shrink.

## Before

### Current desktop card

![Current desktop card](previews/before.png)

### Current phone card

![Current phone card](previews/phone-before.png)

## Inspect and analyze

### Loading storage sources independently

![Loading storage sources independently](previews/loading.png)

### Choose a cutoff

![Choose a cutoff](previews/idle.png)

### Database metadata and logical totals after a refresh failure

![Database metadata and logical totals after a refresh failure](previews/details.png)

### Custom ages and explicit wider scope

![Custom ages](previews/custom.png)

### Local size warning

![Threshold warning](previews/warning.png)

### Scan in progress

![Scan in progress](previews/analyzing.png)

### One deduplicated estimate

![One deduplicated estimate](previews/ready.png)

## Review and run

### Review with optional shrink selected

![Review with optional shrink selected](previews/review.png)

### Verify backup

![Verify backup](previews/backup.png)

### Remove eligible details

![Remove eligible details](previews/cleanup.png)

### Rebuild database file

![Rebuild database file](previews/shrink.png)

### Measure the file and total disk impact

![Measure the file and total disk impact](previews/complete.png)

### Set recurrence independently

![Set recurrence independently](previews/schedule.png)

## Recovery

### Selection changed

![Selection changed](previews/stale.png)

### Reconnect to the current job

![Reconnect to the current job](previews/offline.png)

### No matching details

![No matching details](previews/empty.png)

### Retry analysis

![Retry analysis](previews/error.png)

### Backup failed before removal

![Backup failed before removal](previews/backup-error.png)

### Retry only the shrink step

![Retry only the shrink step](previews/partial.png)

## Phone

### Scan

![Scan](previews/phone-analyzing.png)

### Estimate

![Estimate](previews/phone-ready.png)

### Bottom drawer confirmation

![Bottom drawer confirmation](previews/phone-review.png)

### Results

![Results](previews/phone-complete.png)


### Phone scope and custom ages

![Phone custom ages](previews/phone-custom.png)

### Phone database details

![Phone details](previews/phone-details.png)
