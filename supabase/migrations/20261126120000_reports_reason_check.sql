-- API-08-0: 通報の理由を、DEC-07 で決めた6種類に限る（Go 側の検証は internal/drop の report.go）
-- 理由を増やす・変えるときは、ここと Go の enum とフロントの REPORT_REASONS を合わせて直す
alter table public.reports
  add constraint reports_reason_valid
    check (reason in (
      'targets_person',
      'personal_info',
      'inappropriate_content',
      'copyright_violation',
      'spam',
      'other'
    ));
