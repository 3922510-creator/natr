import type { DiagnosisEntry, DiagnosisProgress } from "@/utils/diagnosis";

import { Alert } from "@/shadcn-bridge/heroui/alert";
import { Button } from "@/shadcn-bridge/heroui/button";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Spinner } from "@/shadcn-bridge/heroui/spinner";

function DiagnosisResultRow({ result }: { result: DiagnosisEntry }) {
  const labels = { internal: "前置 → IX", exit: "IX → 落地", cf: "IX → CF" };
  const label = result.hopKind ? labels[result.hopKind] : result.description;
  const showTarget = result.hopKind === "exit" || result.hopKind === "cf";
  const pending = result.diagnosing;
  const connected = result.success === true;
  const status = pending ? "测试中" : connected ? "已连通" : "未连通";
  const latency = result.averageTime;

  return (
    <li className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-3 py-3">
      <div className="min-w-0 flex-1 break-words text-sm font-medium text-foreground">
        {label}
        {showTarget && result.displayTarget && (
          <div className="mt-1 break-all text-xs font-normal text-default-500">
            {result.displayTarget}
          </div>
        )}
        {!result.hopKind && !pending && !connected && result.message && (
          <div className="mt-1 break-all text-xs font-normal text-default-500">
            {result.message}
          </div>
        )}
      </div>
      <div className="flex shrink-0 items-baseline gap-2">
        <span
          className={`text-xs ${pending ? "text-default-500" : connected ? "text-success" : "text-danger"}`}
        >
          {status}
        </span>
        {!pending &&
          connected &&
          typeof latency === "number" &&
          Number.isFinite(latency) && (
            <span className="text-sm font-semibold tabular-nums text-foreground">
              {latency.toFixed(1)} ms
            </span>
          )}
      </div>
    </li>
  );
}

export interface SharedDiagnosisModalProps {
  error?: string | null;
  isOpen: boolean;
  loading: boolean;
  onOpenChange: (open: boolean) => void;
  onRetry?: () => void | Promise<void>;
  progress: DiagnosisProgress;
  results: readonly DiagnosisEntry[] | null;
  subjectName?: string | null;
  subjectTypeLabel?: string;
  title: string;
}

/** Shared modal view for streaming forward and tunnel diagnosis results. */
export function SharedDiagnosisModal({
  error,
  isOpen,
  loading,
  onOpenChange,
  onRetry,
  progress,
  results,
  subjectName,
  subjectTypeLabel,
  title,
}: SharedDiagnosisModalProps) {
  const hasResults = Boolean(results?.length);
  const route = results?.some((item) => item.hopKind === "cf")
    ? "前置 → IX → CF"
    : results?.some((item) => item.hopKind === "exit")
      ? "前置 → IX → 落地"
      : null;

  return (
    <Modal
      classNames={{
        base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full overflow-hidden",
      }}
      isOpen={isOpen}
      placement="center"
      scrollBehavior="inside"
      size="lg"
      onOpenChange={onOpenChange}
    >
      <ModalContent>
        {() => (
          <>
            <ModalHeader closable className="flex flex-col gap-1">
              <h2 className="text-base font-semibold">{title}</h2>
              {subjectName && (
                <div className="flex min-w-0 items-center gap-2 text-xs font-normal text-default-500">
                  <span className="min-w-0 truncate">{subjectName}</span>
                  {subjectTypeLabel && (
                    <span className="shrink-0">{subjectTypeLabel}</span>
                  )}
                </div>
              )}
            </ModalHeader>
            <ModalBody className="space-y-3 bg-transparent">
              {loading && (
                <div
                  role="status"
                  className="flex items-center gap-2 text-sm text-default-500"
                >
                  <Spinner size="sm" />
                  <span>
                    正在诊断
                    {progress.total > 1
                      ? ` · ${progress.completed}/${progress.total}`
                      : "…"}
                  </span>
                </div>
              )}
              {progress.timedOut ? (
                <Alert color="warning" title="诊断超时" variant="flat" />
              ) : error ? (
                <Alert
                  color="danger"
                  description={error}
                  title="诊断失败"
                  variant="flat"
                />
              ) : null}
              {hasResults && results && (
                <section aria-label="诊断结果" className="space-y-2">
                  <p className="text-xs text-default-500">
                    {route ? `${route} · 分段 TCP 握手延迟` : "TCP 握手延迟"}
                  </p>
                  <ul
                    className="divide-y divide-divider rounded-lg border border-divider"
                    aria-live="polite"
                  >
                    {results.map((result, index) => (
                      <DiagnosisResultRow key={index} result={result} />
                    ))}
                  </ul>
                </section>
              )}
              {!hasResults && !loading && !error && !progress.timedOut && (
                <p className="py-4 text-center text-sm text-default-500">
                  暂无诊断结果
                </p>
              )}
            </ModalBody>
            {onRetry && (
              <ModalFooter>
                <Button color="primary" isDisabled={loading} onPress={onRetry}>
                  重新诊断
                </Button>
              </ModalFooter>
            )}
          </>
        )}
      </ModalContent>
    </Modal>
  );
}
