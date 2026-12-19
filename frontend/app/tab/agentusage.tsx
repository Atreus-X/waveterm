// Copyright 2026, Atreus-X (fork of Wave Terminal by Command Line Inc.)
// SPDX-License-Identifier: Apache-2.0

import { RpcApi } from "@/app/store/wshclientapi";
import { TabRpcClient } from "@/app/store/wshrpcutil";
import { getSettingsKeyAtom } from "@/store/global";
import { cn } from "@/util/util";
import {
    autoUpdate,
    FloatingPortal,
    offset,
    useClick,
    useDismiss,
    useFloating,
    useInteractions,
} from "@floating-ui/react";
import { useAtomValue } from "jotai";
import { memo, useCallback, useEffect, useState } from "react";

const PollIntervalMs = 60000;
const AgentLabels: Record<string, string> = { claude: "Claude Code", codex: "Codex" };

function formatTokens(n: number): string {
    if (n >= 1e9) {
        return (n / 1e9).toFixed(2) + "B";
    }
    if (n >= 1e6) {
        return (n / 1e6).toFixed(1) + "M";
    }
    if (n >= 1e3) {
        return (n / 1e3).toFixed(1) + "K";
    }
    return String(n);
}

function formatRemaining(resetAt: number, now: number): string {
    if (resetAt <= 0) {
        return null;
    }
    const mins = Math.max(0, Math.ceil((resetAt - now) / 60000));
    const days = Math.floor(mins / 1440);
    const hours = Math.floor((mins % 1440) / 60);
    if (days > 0) {
        return `${days}d${hours}h`;
    }
    if (hours > 0) {
        return `${hours}h${mins % 60}m`;
    }
    return `${mins}m`;
}

function formatAge(at: number, now: number): string {
    const mins = Math.floor(Math.max(0, now - at) / 60000);
    if (mins < 1) {
        return "less than a minute ago";
    }
    if (mins < 60) {
        return `${mins} min ago`;
    }
    return `${Math.floor(mins / 60)}h${mins % 60}m ago`;
}

function describeError(error: string): string {
    if (error.includes("EC-TIME")) {
        return "the host took too long to respond";
    }
    return error;
}

function usageColor(ratio: number): string {
    if (ratio >= 1) {
        return "bg-red-500";
    }
    if (ratio >= 0.8) {
        return "bg-yellow-500";
    }
    return "bg-accent";
}

function parseTokens(text: string): number {
    const m = text
        .trim()
        .toLowerCase()
        .match(/^(\d+(?:\.\d+)?)\s*([kmb]?)$/);
    if (m == null) {
        return NaN;
    }
    const mult = { "": 1, k: 1e3, m: 1e6, b: 1e9 }[m[2]];
    return Math.round(parseFloat(m[1]) * mult);
}

const UsageBar = memo(({ used, limit }: { used: number; limit: number }) => {
    const ratio = limit > 0 ? used / limit : 0;
    return (
        <div className="w-full h-1.5 rounded-full bg-white/10 overflow-hidden">
            <div className={cn("h-full", usageColor(ratio))} style={{ width: `${Math.min(ratio, 1) * 100}%` }} />
        </div>
    );
});
UsageBar.displayName = "UsageBar";

const WindowRow = memo(
    ({
        label,
        win,
        limit = 0,
        showReset = true,
    }: {
        label: string;
        win: AgentUsageWindow;
        limit?: number;
        showReset?: boolean;
    }) => {
        const pct = limit > 0 ? Math.round((win.total / limit) * 100) : null;
        const remaining = showReset ? formatRemaining(win.resetat, Date.now()) : null;
        return (
            <div className="flex flex-col gap-1">
                <div className="flex justify-between text-xs">
                    <span className="font-medium">
                        {label}
                        {remaining != null && (
                            <span className="font-normal text-muted"> ({remaining} until reset)</span>
                        )}
                    </span>
                    <span className="text-secondary">
                        {formatTokens(win.total)}
                        {win.planpct != null
                            ? ` · ${Math.round(win.planpct)}% of plan`
                            : limit > 0
                              ? ` / ${formatTokens(limit)} (${pct}%)`
                              : ""}
                    </span>
                </div>
                {win.planpct != null ? (
                    <UsageBar used={win.planpct} limit={100} />
                ) : (
                    limit > 0 && <UsageBar used={win.total} limit={limit} />
                )}
                <div className="text-[11px] text-muted">
                    in {formatTokens(win.input)} · out {formatTokens(win.output)} · cache write{" "}
                    {formatTokens(win.cachewrite)} · cache read {formatTokens(win.cacheread)} · {win.messages} msgs
                </div>
            </div>
        );
    }
);
WindowRow.displayName = "WindowRow";

const LimitInput = memo(
    ({ label, value, onCommit }: { label: string; value: number; onCommit: (v: number) => void }) => {
        const [text, setText] = useState(value > 0 ? String(value) : "");
        useEffect(() => {
            setText(value > 0 ? String(value) : "");
        }, [value]);
        const commit = () => {
            if (text.trim() === "") {
                onCommit(0);
                return;
            }
            const n = parseTokens(text);
            if (isNaN(n)) {
                setText(value > 0 ? String(value) : "");
                return;
            }
            onCommit(n);
        };
        return (
            <label className="flex items-center justify-between gap-2 text-xs">
                {label}
                <input
                    className="w-28 px-1.5 py-0.5 rounded bg-black/30 border border-border text-right"
                    value={text}
                    placeholder="e.g. 5M"
                    onChange={(e) => setText(e.target.value)}
                    onBlur={commit}
                    onKeyDown={(e) => {
                        if (e.key === "Enter") {
                            (e.target as HTMLInputElement).blur();
                        }
                    }}
                />
            </label>
        );
    }
);
LimitInput.displayName = "LimitInput";

const AgentUsageWidgetComponent = () => {
    const agent = useAtomValue(getSettingsKeyAtom("agentusage:agent")) ?? "claude";
    const conn = useAtomValue(getSettingsKeyAtom("agentusage:conn")) ?? "";
    const weeklyLimit = useAtomValue(getSettingsKeyAtom("agentusage:weeklylimit")) ?? 0;
    const sessionLimit = useAtomValue(getSettingsKeyAtom("agentusage:sessionlimit")) ?? 0;
    const sessionHours = useAtomValue(getSettingsKeyAtom("agentusage:sessionhours")) ?? 5;
    const [usage, setUsage] = useState<AgentUsageData>(null);
    const [error, setError] = useState<string>(null);
    const [updatedAt, setUpdatedAt] = useState<number>(null);
    const [connList, setConnList] = useState<string[]>([]);
    const [isOpen, setIsOpen] = useState(false);
    const { refs, floatingStyles, context } = useFloating({
        open: isOpen,
        onOpenChange: setIsOpen,
        placement: "bottom-end",
        middleware: [offset(4)],
        whileElementsMounted: autoUpdate,
    });
    const { getReferenceProps, getFloatingProps } = useInteractions([useClick(context), useDismiss(context)]);

    useEffect(() => {
        setUsage(null);
        setError(null);
        setUpdatedAt(null);
        if (agent === "off") {
            return;
        }
        let cancelled = false;
        // a scan of a big remote log directory can outlast the poll interval; starting another on top of it
        // only adds load to the host that is already slow
        let busy = false;
        const load = async () => {
            if (busy) {
                return;
            }
            busy = true;
            try {
                const data = await RpcApi.AgentUsageCommand(
                    TabRpcClient,
                    { agent, conn: conn === "" ? undefined : conn, sessionhours: sessionHours },
                    { timeout: 90000 }
                );
                if (cancelled) {
                    return;
                }
                setUsage(data);
                setUpdatedAt(Date.now());
                setError(null);
            } catch (e) {
                if (!cancelled) {
                    setError(String(e?.message ?? e));
                }
            } finally {
                busy = false;
            }
        };
        load();
        const timer = setInterval(load, PollIntervalMs);
        return () => {
            cancelled = true;
            clearInterval(timer);
        };
    }, [agent, conn, sessionHours]);

    useEffect(() => {
        if (!isOpen) {
            return;
        }
        // SSH connections and WSL distros are listed by separate calls; the WSL one fails on machines without WSL.
        Promise.all([
            RpcApi.ConnListCommand(TabRpcClient, { timeout: 2000 }).catch((): string[] => []),
            RpcApi.WslListCommand(TabRpcClient, { timeout: 2000 }).catch((): string[] => []),
        ]).then(([sshList, wslList]) =>
            setConnList([...(sshList ?? []), ...(wslList ?? []).map((distro) => `wsl://${distro}`)])
        );
    }, [isOpen]);

    const setSetting = useCallback((settings: Partial<SettingsType>) => {
        RpcApi.SetConfigCommand(TabRpcClient, settings as SettingsType);
    }, []);

    const connOptions = conn !== "" && !connList.includes(conn) ? [conn, ...connList] : connList;

    let meter: React.ReactNode;
    if (agent === "off") {
        meter = <i className="fa fa-gauge-high" />;
    } else if (error != null && usage == null) {
        meter = <i className="fa fa-triangle-exclamation text-yellow-500" />;
    } else if (usage == null) {
        meter = <span className="text-muted">…</span>;
    } else {
        const now = Date.now();
        const segments = [
            { label: `${sessionHours}h`, win: usage.session, limit: sessionLimit },
            { label: "7d", win: usage.week, limit: weeklyLimit },
        ];
        meter = (
            <>
                {segments.map((seg, i) => {
                    const remaining = formatRemaining(seg.win.resetat, now);
                    let value = formatTokens(seg.win.total);
                    if (seg.win.planpct != null) {
                        value = `${Math.round(seg.win.planpct)}%`;
                    } else if (seg.limit > 0) {
                        value = `${Math.round((seg.win.total / seg.limit) * 100)}%`;
                    }
                    return (
                        <span key={seg.label} className="whitespace-nowrap">
                            {i > 0 && <span className="text-muted"> · </span>}
                            <span className="font-medium">
                                {seg.label} {value}
                            </span>
                            {remaining != null && <span className="text-muted"> (resets {remaining})</span>}
                        </span>
                    );
                })}
                {error != null && (
                    <i
                        className="fa fa-triangle-exclamation text-yellow-500"
                        title="Couldn't refresh; showing the last result"
                    />
                )}
            </>
        );
    }

    return (
        <>
            <div
                ref={refs.setReference}
                {...getReferenceProps()}
                className="flex items-center gap-1.5 px-2 mb-1 h-[22px] text-xs rounded-sm cursor-pointer hover:bg-hover transition-colors"
                style={{ WebkitAppRegion: "no-drag" } as any}
                title={agent === "off" ? "AI agent usage" : `${AgentLabels[agent] ?? agent} usage`}
            >
                {meter}
            </div>
            {isOpen && (
                <FloatingPortal>
                    <div
                        ref={refs.setFloating}
                        style={floatingStyles}
                        {...getFloatingProps()}
                        className="z-[1000] w-80 p-3 flex flex-col gap-3 rounded-md bg-modalbg border border-border shadow-lg text-primary"
                    >
                        {usage != null && (
                            <>
                                <WindowRow
                                    label={`Session (${sessionHours}h)`}
                                    win={usage.session}
                                    limit={sessionLimit}
                                />
                                <WindowRow label="Today" win={usage.today} showReset={false} />
                                <WindowRow label="Last 7 days" win={usage.week} limit={weeklyLimit} />
                            </>
                        )}
                        {usage != null && !usage.available && (
                            <div className="text-xs text-yellow-500">
                                No {AgentLabels[agent] ?? agent} logs found on {conn === "" ? "this machine" : conn}.
                            </div>
                        )}
                        {error != null && usage == null && (
                            <div className="text-xs text-red-400 break-words">{describeError(error)}</div>
                        )}
                        {error != null && usage != null && (
                            <div className="text-xs text-yellow-500 break-words">
                                Couldn't refresh ({describeError(error)}); showing the result from{" "}
                                {formatAge(updatedAt, Date.now())}.
                            </div>
                        )}
                        <div className="text-[11px] text-muted">
                            Counts input + output + cache-write tokens read from the agent's local logs. For Claude
                            Code, plan percentages and reset times come from ~/.claude/rate-limits.json when its
                            statusline script saves them (see the docs); otherwise the budgets below are used.
                        </div>
                        <div className="flex flex-col gap-2 pt-2 border-t border-border">
                            <label className="flex items-center justify-between gap-2 text-xs">
                                Agent
                                <select
                                    className="w-40 px-1.5 py-0.5 rounded bg-black/30 border border-border"
                                    value={agent}
                                    onChange={(e) => setSetting({ "agentusage:agent": e.target.value })}
                                >
                                    <option value="off">Off</option>
                                    <option value="claude">Claude Code</option>
                                    <option value="codex">Codex</option>
                                </select>
                            </label>
                            <label className="flex items-center justify-between gap-2 text-xs">
                                Runs on
                                <select
                                    className="w-40 px-1.5 py-0.5 rounded bg-black/30 border border-border"
                                    value={conn}
                                    onChange={(e) => setSetting({ "agentusage:conn": e.target.value })}
                                >
                                    <option value="">This machine</option>
                                    {connOptions.map((c) => (
                                        <option key={c} value={c}>
                                            {c}
                                        </option>
                                    ))}
                                </select>
                            </label>
                            <label className="flex items-center justify-between gap-2 text-xs">
                                Session length (hours)
                                <input
                                    type="number"
                                    min={1}
                                    max={24}
                                    className="w-28 px-1.5 py-0.5 rounded bg-black/30 border border-border text-right"
                                    defaultValue={sessionHours}
                                    key={sessionHours}
                                    onBlur={(e) => {
                                        const n = parseInt(e.target.value);
                                        if (n >= 1 && n <= 24 && n !== sessionHours) {
                                            setSetting({ "agentusage:sessionhours": n });
                                        }
                                    }}
                                />
                            </label>
                            <LimitInput
                                label="Session limit (tokens)"
                                value={sessionLimit}
                                onCommit={(v) => setSetting({ "agentusage:sessionlimit": v })}
                            />
                            <LimitInput
                                label="Weekly limit (tokens)"
                                value={weeklyLimit}
                                onCommit={(v) => setSetting({ "agentusage:weeklylimit": v })}
                            />
                            {conn !== "" && (
                                <div className="text-[11px] text-muted">
                                    Remote hosts are read through wsh when it is installed, otherwise over SFTP.
                                </div>
                            )}
                        </div>
                    </div>
                </FloatingPortal>
            )}
        </>
    );
};
AgentUsageWidgetComponent.displayName = "AgentUsageWidgetComponent";

export const AgentUsageWidget = memo(AgentUsageWidgetComponent);
