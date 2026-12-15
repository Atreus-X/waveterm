// Copyright 2026, Atreus-X (fork of Wave Terminal by Command Line Inc.)
// SPDX-License-Identifier: Apache-2.0

import * as semver from "semver";

export type ForkRelease = { version: string; date: string; body: string };

const HeadingRe = /^### v(\d+\.\d+\.\d+) \(Atreus fork\) (?:&mdash;|—) (.+)$/;
const MaxSinceUpdate = 5;

// the fork's own sections of docs/docs/releasenotes.mdx, in file order (newest first)
export function parseForkReleases(notes: string): ForkRelease[] {
    const rtn: ForkRelease[] = [];
    let cur: ForkRelease = null;
    for (const line of (notes ?? "").split(/\r?\n/)) {
        const m = HeadingRe.exec(line);
        if (m) {
            cur = { version: m[1], date: m[2].trim(), body: "" };
            rtn.push(cur);
        } else if (/^##/.test(line)) {
            cur = null;
        } else if (cur) {
            cur.body += line + "\n";
        }
    }
    rtn.forEach((r) => (r.body = r.body.trim()));
    return rtn;
}

// what to show after an update: releases newer than the one last seen, up to the running version. With
// nothing recorded yet (an install from before this popup) that is just the newest of them. A beta of
// x.y.z comes before x.y.z, so that release's notes wait for the release itself.
export function releasesToAnnounce(releases: ForkRelease[], current: string, lastSeen: string): ForkRelease[] {
    if (!semver.valid(current)) return [];
    const upToCurrent = releases.filter((r) => semver.lte(r.version, current));
    if (!semver.valid(lastSeen)) return upToCurrent.slice(0, 1);
    return upToCurrent.filter((r) => semver.gt(r.version, lastSeen)).slice(0, MaxSinceUpdate);
}
