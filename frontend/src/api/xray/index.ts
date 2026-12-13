import { AxiosPromise } from "axios";
import request from "@/utils/request";
import type {
  XrayCAStatus,
  XraySettings,
  XrayStatus,
  XrayTestResult,
  XrayValidation,
} from "./types";

export const getXraySettingsApi = (): AxiosPromise<XraySettings> =>
  request({ url: "/xray/settings", method: "get", params: { active: 1 } });

export const saveAppliedNodesApi = (data: XraySettings): AxiosPromise =>
  request({ url: "/xray/draft", method: "post", params: { apply: 1 }, data: {version: data.version, outbounds: data.outbounds} });

export const saveXrayDraftApi = (data: XraySettings): AxiosPromise =>
  request({ url: "/xray/draft", method: "post", data });

export interface XrayInstallResult {
  id: string;
  state: "pending" | "succeeded" | "failed";
  error?: string;
}

export const beginXrayInstallApi = (version: string): AxiosPromise<XrayInstallResult> =>
  request({ url: "/xray/installJob", method: "post", data: { version } });

export const getXrayInstallStatusApi = (): AxiosPromise<XrayInstallResult | null> =>
  request({ url: "/xray/installJob", method: "get" });

export const validateXrayApi = (): AxiosPromise<XrayValidation> =>
  request({ url: "/xray/validate", method: "post" });

export const applyXrayApi = (): AxiosPromise =>
  request({ url: "/xray/apply", method: "post" });

export const getXrayStatusApi = (): AxiosPromise<XrayStatus> =>
  request({ url: "/xray/status", method: "get" });

export const uploadXrayCAApi = (data: FormData): AxiosPromise<XrayCAStatus> =>
  request({
    url: "/xray/ca",
    method: "post",
    headers: { "Content-Type": "multipart/form-data" },
    data,
  });

export const importXrayCAApi = (path: string): AxiosPromise<XrayCAStatus> =>
  request({ url: "/xray/ca/import", method: "post", data: { path } });

export const startXrayApi = (): AxiosPromise =>
  request({ url: "/xray/start", method: "post" });
export const stopXrayApi = (): AxiosPromise =>
  request({ url: "/xray/stop", method: "post" });
export const restartXrayApi = (): AxiosPromise =>
  request({ url: "/xray/restart", method: "post" });
export const testXrayOutboundApi = (
  id: string,
  protocol: "tcp" | "udp"
): AxiosPromise<XrayTestResult> =>
  request({ url: "/xray/test", method: "post", data: { id, protocol } });
