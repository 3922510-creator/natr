import { createTunnelFormDefaults } from "@/pages/tunnel/form";
import { Tunnel, TunnelForm } from "@/pages/tunnel/types";

/** Defaults and API mapping helpers for the tunnel page (no React state). */
export const DEFAULT_PROBE_TARGET_HOST = "www.bing.com";
export const DEFAULT_PROBE_TARGET_PORT = 443;

export const getTunnelDiagnosisTarget = () => ({
  targetIp: DEFAULT_PROBE_TARGET_HOST,
  targetPort: DEFAULT_PROBE_TARGET_PORT,
});

export const createTypedTunnelFormDefaults = (): TunnelForm =>
  createTunnelFormDefaults() as TunnelForm;

export const TUNNEL_ORDER_KEY = "tunnel-order";

export const mapTunnelApiItems = (items: any[]): Tunnel[] => {
  return (items || []).map((tunnel) => ({
    ...tunnel,
    type: 1,
    inx: tunnel.inx ?? 0,
    inNodeId: Array.isArray(tunnel.inNodeId) ? tunnel.inNodeId : [],
    relayNodeId: Number(tunnel.relayNodeId) || 0,
    inIp: tunnel.inIp || "",
    flow: tunnel.flow ?? 1,
    trafficRatio: tunnel.trafficRatio ?? 1,
    status: typeof tunnel.status === "number" ? tunnel.status : 0,
    createdTime: tunnel.createdTime || "",
  }));
};
