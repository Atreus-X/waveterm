// Copyright 2026, Atreus-X (fork of Wave Terminal by Command Line Inc.)
// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "vitest";
import releaseNotes from "../../../docs/docs/releasenotes.mdx?raw";
import { parseForkReleases, releasesToAnnounce } from "./whatsnew-util";

const Notes = `# Release Notes

### v1.2.0 (Atreus fork) &mdash; Mar 1, 2026

Second.

- **A** - a

### v1.1.0 (Atreus fork) &mdash; Feb 1, 2026

First.

### v0.9.0 &mdash; Jan 1, 2026

Upstream.
`;

const versions = (current: string, lastSeen: string) =>
    releasesToAnnounce(parseForkReleases(Notes), current, lastSeen).map((r) => r.version);

test("parseForkReleases keeps only the fork's sections", () => {
    const releases = parseForkReleases(Notes);
    expect(releases.map((r) => r.version)).toEqual(["1.2.0", "1.1.0"]);
    expect(releases[0]).toEqual({ version: "1.2.0", date: "Mar 1, 2026", body: "Second.\n\n- **A** - a" });
    expect(releases[1].body).toBe("First.");
});

test("releasesToAnnounce shows what is new since the last seen version", () => {
    expect(versions("1.2.0", "1.0.0")).toEqual(["1.2.0", "1.1.0"]);
    expect(versions("1.2.0", "1.1.0")).toEqual(["1.2.0"]);
    expect(versions("1.2.0", "1.2.0")).toEqual([]);
    expect(versions("1.1.0", "1.2.0")).toEqual([]);
    expect(versions("1.2.0", undefined)).toEqual(["1.2.0"]);
    expect(versions("1.2.0-beta.1", "1.1.0")).toEqual([]);
    expect(versions("1.2.0", "1.2.0-beta.1")).toEqual(["1.2.0"]);
    expect(versions(undefined, "1.0.0")).toEqual([]);
});

test("the real release notes parse, newest first", () => {
    const releases = parseForkReleases(releaseNotes);
    expect(releases.length).toBeGreaterThan(10);
    expect(releases.map((r) => r.version)).toContain("0.17.11");
    expect(releases.every((r) => r.body.length > 0)).toBe(true);
});
