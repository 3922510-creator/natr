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

const hopLabels = {
  internal: "入口 → 中转",
  exit: "中转 → 落地",
  cf: "中转 → CF",
};

function DiagnosisResultRow({ result }: { result: DiagnosisEntry }) {
  const pending = result.diagnosing;
  const connected = result.success === true;
  const status = pending ? "测试中" : connected ? "已连通" : "未连通";
  const latency = result.averageTime;

  return (
    <li className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-3 py-3">
      <div className="min-w-0 flex-1 break-words text-sm font-medium text-foreground">
        {result.hopKind ? hopLabels[result.hopKind] : result.description}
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

function DiagnosisLink({
  label,
  result,
}: {
  label: string;
  result: DiagnosisEntry;
}) {
  const pending = result.diagnosing;
  const connected = result.success === true;
  const latency = result.averageTime;
  const measured =
    typeof latency === "number" && Number.isFinite(latency) && latency >= 0;
  const state = pending ? "测试中" : connected ? "已连通" : "未连通";
  const showLatency = !pending && connected && measured;

  return (
    <div className="relative flex h-12 min-w-0 flex-1 flex-col items-center justify-center text-center">
      <span className="sr-only">{label}：</span>
      <span
        className={`relative -top-2 text-xs font-medium leading-tight tabular-nums ${pending ? "text-default-500" : connected ? "text-foreground" : "text-danger"}`}
      >
        {showLatency ? (
          <>
            <span className="sr-only">已连通，</span>
            {latency.toFixed(1)} ms
          </>
        ) : (
          state
        )}
      </span>
      <span
        aria-hidden="true"
        className={`pointer-events-none absolute inset-x-0 top-[calc(50%+6px)] border-t ${pending ? "border-dashed text-default-400" : connected ? "text-success" : "border-dashed text-danger"} after:absolute after:-top-[3px] after:right-[2px] after:size-[5px] after:rotate-45 after:border-t after:border-r`}
      />
    </div>
  );
}

const topologyNode =
  "flex min-h-12 items-center justify-center rounded-lg border border-divider bg-content1 px-0.5 text-center text-xs font-medium text-foreground";

type DirectTargetLabel = "外网" | "目标";

function DirectDiagnosisRow({
  result,
  targetLabel,
}: {
  result: DiagnosisEntry;
  targetLabel: DirectTargetLabel;
}) {
  const host = result.targetIp ?? "";
  const target = result.targetPort
    ? `${host.includes(":") && !host.startsWith("[") ? `[${host}]` : host}:${result.targetPort}`
    : host;
  const ingress = targetLabel === "目标"
    ? result.displayIngress || "未取得入口地址"
    : result.nodeName !== `node_${result.nodeId}` ? result.nodeName : undefined;

  return (
    <li className="px-2 py-2 sm:px-3">
      <div className="grid grid-cols-[minmax(0,1fr)_minmax(4.5rem,1fr)_minmax(0,1fr)] items-start">
        <div className="min-w-0">
          <div className={topologyNode}>入口</div>
          {ingress && (
            <p className="mt-1 text-center text-xs text-default-500 [overflow-wrap:anywhere]">
              {ingress}
            </p>
          )}
        </div>
        <DiagnosisLink label={`入口 → ${targetLabel}`} result={result} />
        <div className="min-w-0">
          <div className={topologyNode}>{targetLabel}</div>
          <p className="mt-1 text-center text-xs text-default-500 [overflow-wrap:anywhere]">
            {target}
          </p>
        </div>
      </div>
      {!result.diagnosing && !result.success && result.message && (
        <p className="mt-2 text-xs text-default-500 [overflow-wrap:anywhere]">
          {result.message}
        </p>
      )}
    </li>
  );
}

function DiagnosisTopology({
  entries,
  destinations,
}: {
  entries: readonly DiagnosisEntry[];
  destinations: readonly DiagnosisEntry[];
}) {
  const singleDestination = destinations.length === 1 ? destinations[0] : null;

  return (
    <div
      aria-live="polite"
      className="rounded-lg border border-divider bg-content2/40 p-2 sm:p-3"
    >
      <div
        className={`grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] ${entries.length === 1 && singleDestination ? "items-start" : ""}`}
      >
        <ol className="flex min-w-0 flex-col justify-center gap-2">
          {entries.map((entry, index) => {
            const label = entries.length > 1 ? `入口 ${index + 1}` : "入口";

            return (
              <li key={index} className="flex items-start">
                <div className={`${topologyNode} w-12 shrink-0 sm:w-16`}>
                  {label}
                </div>
                <DiagnosisLink label={`${label} → 中转`} result={entry} />
              </li>
            );
          })}
        </ol>
        <div
          className={`${topologyNode} w-12 border-primary/30 bg-primary/5 sm:w-16`}
        >
          中转
        </div>
        <ol className="flex min-w-0 flex-col justify-center gap-2">
          {destinations.map((destination, index) => {
            const label = destination.hopKind === "cf" ? "CF" : "落地";
            const nodeLabel =
              destinations.length > 1 ? `${label} ${index + 1}` : label;

            return (
              <li key={index} className="flex items-center">
                <DiagnosisLink
                  label={`中转 → ${nodeLabel}`}
                  result={destination}
                />
                <div className={`${topologyNode} w-12 shrink-0 sm:w-16`}>
                  {nodeLabel}
                </div>
              </li>
            );
          })}
        </ol>
      </div>
      {(entries.some((item) => item.displayIngress) ||
        destinations.some((item) => item.displayTarget)) && (
        <div className="mt-2 grid grid-cols-2 gap-x-3 text-xs text-default-500 [overflow-wrap:anywhere]">
          <ul className="min-w-0 space-y-1">
            {entries.map(
              (item, index) =>
                item.displayIngress && (
                  <li key={index}>
                    入口{entries.length > 1 ? ` ${index + 1}` : ""}：
                    {item.displayIngress}
                  </li>
                ),
            )}
          </ul>
          <ul className="min-w-0 space-y-1 text-right">
            {destinations.map(
              (item, index) =>
                item.displayTarget && (
                  <li key={index}>
                    {!singleDestination && `落地 ${index + 1}：`}
                    {item.displayTarget}
                  </li>
                ),
            )}
          </ul>
        </div>
      )}
    </div>
  );
}

export interface SharedDiagnosisModalProps {
  directTargetLabel: DirectTargetLabel;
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
  directTargetLabel,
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
  const entries = results?.filter((item) => item.hopKind === "internal") ?? [];
  const destinations =
    results?.filter(
      (item) => item.hopKind === "exit" || item.hopKind === "cf",
    ) ?? [];
  const hasTopology = entries.length > 0 && destinations.length > 0;
  const otherResults = hasTopology
    ? results?.filter((item) => !item.hopKind)
    : results;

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
                  className="flex items-center gap-2 text-sm text-default-500"
                  role="status"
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
                    {hasTopology ? "分段 TCP 握手延迟" : "TCP 握手延迟"}
                  </p>
                  {!hasTopology && directTargetLabel === "目标" && results.some((item) => !item.hopKind && item.fromChainType === 1 && item.targetIp) && (
                    <p className="text-xs text-default-500">
                      由入口节点直连目标，不验证入口端口是否可从公网访问。
                    </p>
                  )}
                  {hasTopology && (
                    <DiagnosisTopology
                      destinations={destinations}
                      entries={entries}
                    />
                  )}
                  {otherResults && otherResults.length > 0 && (
                    <ul
                      aria-live="polite"
                      className="divide-y divide-divider rounded-lg border border-divider"
                    >
                      {otherResults.map((result, index) =>
                        !result.hopKind &&
                        result.fromChainType === 1 &&
                        result.targetIp ? (
                          <DirectDiagnosisRow
                            key={index}
                            result={result}
                            targetLabel={directTargetLabel}
                          />
                        ) : (
                          <DiagnosisResultRow key={index} result={result} />
                        ),
                      )}
                    </ul>
                  )}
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
