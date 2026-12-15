// Copyright 2026, Atreus-X (fork of Wave Terminal by Command Line Inc.)
// SPDX-License-Identifier: Apache-2.0

import { Button } from "@/app/element/button";
import { Markdown } from "@/app/element/markdown";
import { FlexiModal } from "@/app/modals/modal";
import { disableGlobalKeybindings, enableGlobalKeybindings, globalRefocus } from "@/app/store/keymodel";
import { modalsModel } from "@/app/store/modalmodel";
import { memo, useEffect } from "react";
import releaseNotes from "../../../docs/docs/releasenotes.mdx?raw";
import { ForkRelease, parseForkReleases } from "./whatsnew-util";

export const ForkReleases = parseForkReleases(releaseNotes);

type WhatsNewContentProps = {
    releases: ForkRelease[];
    onClose: () => void;
};

export const WhatsNewContent = memo(({ releases, onClose }: WhatsNewContentProps) => (
    <div className="flex min-h-0 flex-col gap-4">
        <div className="unselectable text-center text-[22px] text-foreground">What's new</div>
        <div className="flex max-h-[60vh] min-h-0 flex-col gap-6 overflow-y-auto pr-2">
            {releases.map((r) => (
                <section key={r.version} className="flex flex-col gap-2">
                    <div className="flex items-baseline gap-2 border-b border-border pb-1">
                        <span className="text-base font-semibold text-foreground">v{r.version}</span>
                        <span className="text-xs text-muted">{r.date}</span>
                    </div>
                    <Markdown text={r.body} className="text-sm" scrollable={false} />
                </section>
            ))}
        </div>
        <div className="flex justify-center">
            <Button className="font-[600]" onClick={onClose}>
                Continue
            </Button>
        </div>
    </div>
));
WhatsNewContent.displayName = "WhatsNewContent";

// opened after an update with the releases that are new, and from the menu with all of them
const ForkWhatsNewModal = ({ releases }: { releases?: ForkRelease[] }) => {
    useEffect(() => {
        disableGlobalKeybindings();
        return () => {
            enableGlobalKeybindings();
        };
    }, []);

    const close = () => {
        modalsModel.popModal();
        setTimeout(() => globalRefocus(), 10);
    };

    return (
        <FlexiModal className="w-[650px] rounded-[10px] !p-[30px]" onClickBackdrop={close}>
            <WhatsNewContent releases={releases ?? ForkReleases} onClose={close} />
        </FlexiModal>
    );
};
ForkWhatsNewModal.displayName = "ForkWhatsNewModal";

export { ForkWhatsNewModal };
