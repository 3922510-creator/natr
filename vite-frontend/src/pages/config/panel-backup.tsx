import { useRef, useState } from "react";
import axios from "axios";
import toast from "react-hot-toast";

import { useI18n } from "@/i18n";
import { ConfigCard, ConfigCardGrid } from "@/pages/config/section";
import { Button } from "@/shadcn-bridge/heroui/button";
import { clearSession } from "@/utils/session";

const maxBytes = 128 * 1024 * 1024;

async function backupRequest(action: "download" | "restore", file?: File) {
  const base = (axios.defaults.baseURL || "/api/v1/").replace(/\/?$/, "/");
  const headers: Record<string, string> = { "X-NATR-Browser": "1" };

  if (file) {
    headers["Content-Type"] = "application/octet-stream";
    headers["X-NATR-Restore"] = "confirm";
  }
  const response = await fetch(`${base}config/backup/${action}`, {
    method: "POST",
    credentials: "include",
    cache: "no-store",
    headers,
    body: file,
  });
  const type = response.headers.get("Content-Type") || "";

  if (type.includes("application/json")) {
    const result = await response.json();

    if (response.ok && action === "restore" && result.code === 0) return null;
    throw new Error(result.msg || `HTTP ${response.status}`);
  }
  if (response.ok && action === "download" && type.includes("application/octet-stream")) {
    return response;
  }
  throw new Error(`HTTP ${response.status}`);
}

export function PanelBackupSettings() {
  const { t: tr } = useI18n();
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File>();
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState<"download" | "restore" | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [restored, setRestored] = useState(false);

  const run = async (action: "download" | "restore") => {
    if (busy || restored || (action === "restore" && (!file || !confirmed))) return;
    setBusy(action);
    setError("");
    setNotice("");
    try {
      const response = await backupRequest(action, action === "restore" ? file : undefined);

      if (response) {
        const blob = await response.blob();
        const filename = response.headers.get("Content-Disposition")
          ?.match(/filename="?(natr-[\w-]+\.natr-backup)/)?.[1] || "natr-panel.natr-backup";
        const url = URL.createObjectURL(blob);
        const link = document.createElement("a");

        link.href = url;
        link.download = filename;
        document.body.append(link);
        link.click();
        link.remove();
        window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
        toast.success(tr("备份已生成"));
        if (response.headers.get("X-NATR-Backup-Notice") === "telegram-needs-setup") {
          setNotice(tr("旧 Telegram Token 无法解密，未写入备份。迁移后请重新填写 Token 并启用通知。"));
        }
      } else {
        setRestored(true);
        clearSession();
        window.location.assign("/login");
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : tr("请求失败，请重试"));
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className="space-y-4">
      <ConfigCardGrid>
        <ConfigCard title={tr("下载备份")}>
          <p className="text-sm text-default-600">
            {tr("保存用户、节点、隧道、转发、用量和面板设置，不包含登录会话、域名解析或证书。备份未加密，含敏感凭据，请妥善保管。")}
          </p>
          <Button className="min-h-11" isDisabled={!!busy || restored} isLoading={busy === "download"} variant="flat" onPress={() => void run("download")}>
            {tr("下载备份")}
          </Button>
        </ConfigCard>
        <ConfigCard title={tr("从备份恢复")}>
          <p className="text-sm text-default-600">
            {tr("仅在没有业务数据的新面板上恢复。请使用同版本导出的备份（最大 128 MiB）。恢复后，使用旧面板的账号重新登录。")}
          </p>
          <input
            ref={input}
            accept=".natr-backup"
            className="sr-only"
            tabIndex={-1}
            type="file"
            aria-label={tr("选择备份文件")}
            onChange={(event) => {
              const next = event.target.files?.[0];

              setConfirmed(false);
              setFile(next && next.size > 0 && next.size <= maxBytes ? next : undefined);
              setError(next && (next.size === 0 || next.size > maxBytes) ? tr("请选择不超过 128 MiB 的非空备份文件") : "");
              event.target.value = "";
            }}
          />
          <Button className="min-h-11" isDisabled={!!busy || restored} variant="flat" onPress={() => input.current?.click()}>
            {tr("选择备份文件")}
          </Button>
          {file && !restored && (
            <div className="space-y-3">
              <p className="break-all text-sm font-medium" aria-live="polite">{file.name}</p>
              <label className="flex min-h-11 items-center gap-2 text-sm">
                <input checked={confirmed} className="size-4 shrink-0" disabled={!!busy} type="checkbox" onChange={(event) => setConfirmed(event.target.checked)} />
                {tr("我确认用此备份替换新面板的账号和设置")}
              </label>
              <Button className="min-h-11" color="danger" isDisabled={!confirmed || !!busy} isLoading={busy === "restore"} variant="flat" onPress={() => void run("restore")}>
                {tr("确认恢复")}
              </Button>
            </div>
          )}
        </ConfigCard>
      </ConfigCardGrid>
      {notice && <p className="text-sm text-warning-700 dark:text-warning-300" role="status">{notice}</p>}
      {error && <p className="text-sm text-danger" role="alert">{error}</p>}
      {restored && <p role="status">{tr("恢复成功，正在返回登录页")}</p>}
    </div>
  );
}
