import type { LintIssue, LintResult } from '../lint/promptLint';
import type { PromptQAReportView } from '../creativeRepository';
import { Badge, Button, Icon } from '../../../shared/ui';

interface PromptPreflightQaCardProps {
  result: LintResult;
  onAutoFix: (issueMessage: string) => void;
  projectId: string;
  qaReport: PromptQAReportView | null;
  qaError: string | null;
  qaChecking: boolean;
  onRunQACheck: () => void;
}

function overallTone(
  result: LintResult,
  qaReport: PromptQAReportView | null,
): 'success' | 'warning' | 'danger' {
  if (
    result.issues.some((i) => i.severity === 'error') ||
    qaReport?.status === 'error'
  ) {
    return 'danger';
  }
  if (
    result.issues.some((i) => i.severity === 'warning') ||
    qaReport?.status === 'warning'
  ) {
    return 'warning';
  }
  return 'success';
}

function severityBadge(issue: LintIssue) {
  if (issue.severity === 'error') return <Badge tone="danger">ต้องแก้</Badge>;
  if (issue.severity === 'warning') return <Badge tone="warning">ควรระวัง</Badge>;
  return <Badge tone="neutral">ข้อมูล</Badge>;
}

const QA_CATEGORY_LABELS: Record<string, string> = {
  object_count: 'จำนวนวัตถุ',
  continuity: 'ความต่อเนื่อง',
  physics: 'ฟิสิกส์',
  other: 'อื่น ๆ',
};

const QA_SEVERITY_TONES: Record<string, 'success' | 'warning' | 'danger' | 'neutral'> = {
  pass: 'success',
  warning: 'warning',
  error: 'danger',
};

export function PromptPreflightQaCard({
  result,
  onAutoFix,
  projectId,
  qaReport,
  qaError,
  qaChecking,
  onRunQACheck,
}: PromptPreflightQaCardProps) {
  const tone = overallTone(result, qaReport);
  const lintIssueCount = result.issues.filter((i) => i.severity !== 'info').length;
  const qaIssueCount =
    qaReport && Array.isArray(qaReport.issues)
      ? qaReport.issues.filter((i) => i.severity !== 'pass').length
      : 0;
  const totalIssues = lintIssueCount + qaIssueCount;

  const heading =
    tone === 'danger'
      ? `Prompt Preflight QA: ต้องแก้ก่อนส่ง (${totalIssues} จุด)`
      : tone === 'warning'
        ? `Prompt Preflight QA: พบ ${totalIssues} ข้อควรระวัง`
        : 'Prompt Preflight QA ผ่านทุกเกณฑ์';

  return (
    <section className="studio-qa" aria-label="Prompt Preflight QA">
      <div className="studio-qa__header">
        <div className="studio-qa__title-group">
          <span className={`studio-qa__icon studio-qa__icon--${tone}`} aria-hidden="true">
            <Icon
              name={tone === 'success' ? 'check' : 'alertTriangle'}
              size={16}
            />
          </span>
          <div className="studio-qa__heading-copy">
            <h3 className={`studio-qa__heading studio-qa__heading--${tone}`}>
              {heading}
            </h3>
            <p className="studio-qa__summary">
              Layer 1 โครงสร้าง:{' '}
              <strong className={lintIssueCount === 0 ? 'studio-qa__ok' : 'studio-qa__warn'}>
                {lintIssueCount === 0 ? 'ผ่าน (ฟรี ฿0)' : `พบ ${lintIssueCount} จุด`}
              </strong>
              {' · '}
              Layer 2 AI Physics QA:{' '}
              <strong
                className={
                  qaReport
                    ? qaReport.status === 'pass'
                      ? 'studio-qa__ok'
                      : 'studio-qa__warn'
                    : ''
                }
              >
                {qaReport
                  ? qaReport.status === 'pass'
                    ? 'ผ่าน'
                    : `แนะนำแก้ไข ${qaIssueCount} จุด`
                  : 'ยังไม่ตรวจ'}
              </strong>
              {qaReport?.cached && ' (ผลแคช)'}
            </p>
          </div>
        </div>

        <Button
          variant="outline"
          size="sm"
          loading={qaChecking}
          onClick={onRunQACheck}
          disabled={projectId.length === 0}
        >
          <Icon name="sparkles" size={14} />
          ตรวจ Physics &amp; Continuity (AI)
        </Button>
      </div>

      {result.issues.length > 0 && (
        <ul className="studio-qa__list">
          {result.issues.map((issue, index) => (
            <li
              key={`${issue.rule}-${index}`}
              className={`studio-qa__item studio-qa__item--${issue.severity === 'error' ? 'danger' : issue.severity === 'warning' ? 'warning' : 'info'}`}
            >
              <div className="studio-qa__item-body">
                {severityBadge(issue)}
                <span className="studio-qa__item-text">{issue.message}</span>
              </div>
              {issue.severity !== 'info' && (
                <Button
                  variant="primary"
                  size="sm"
                  onClick={() => onAutoFix(issue.message)}
                >
                  <Icon name="sparkles" size={14} />
                  ให้ AI แก้จุดนี้ให้
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}

      {qaReport && (
        <div className="studio-qa__report">
          {qaReport.summary && (
            <p className="studio-qa__report-summary">{qaReport.summary}</p>
          )}
          {Array.isArray(qaReport.issues) && qaReport.issues.length > 0 && (
            <ul className="studio-qa__list">
              {qaReport.issues.map((issue, index) => (
                <li
                  key={`qa-${index}`}
                  className={`studio-qa__item studio-qa__item--${issue.severity === 'error' ? 'danger' : issue.severity === 'warning' ? 'warning' : 'info'}`}
                >
                  <div className="studio-qa__item-body">
                    <Badge tone={QA_SEVERITY_TONES[issue.severity] ?? 'neutral'}>
                      {QA_CATEGORY_LABELS[issue.category] ?? issue.category}
                    </Badge>
                    <span className="studio-qa__item-text">
                      {issue.shot && <strong>{issue.shot}: </strong>}
                      {issue.message}
                      {issue.suggestion && (
                        <span className="studio-qa__suggestion">
                          {' '}— แนะนำ: {issue.suggestion}
                        </span>
                      )}
                    </span>
                  </div>
                  {issue.severity !== 'pass' && (
                    <Button
                      variant="primary"
                      size="sm"
                      onClick={() =>
                        onAutoFix(
                          `${issue.shot ? `${issue.shot}: ` : ''}${issue.message}${issue.suggestion ? ` (แนะนำ: ${issue.suggestion})` : ''}`,
                        )
                      }
                    >
                      <Icon name="sparkles" size={14} />
                      ให้ AI แก้จุดนี้ให้
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}

      {qaError && (
        <p className="studio-qa__error" role="status">
          {qaError}
        </p>
      )}
    </section>
  );
}
