import type { Metadata } from "next";
import { Suspense } from "react";

import { PageHeader } from "@/components/shared/page-header";
import { PermissionGate } from "@/components/shared/permission-gate";
import { BoardSkeleton, BoardView } from "@/features/board/components/board-view";

export const metadata: Metadata = { title: "Board" };

/** The team board (Phase 12e): every role reads it. */
export default function BoardPage() {
  return (
    <PermissionGate permission="board.view">
      {/* The view reads the address (a card opened from search), so it waits for it. */}
      <Suspense
        fallback={
          <>
            <PageHeader title="Board" />
            <BoardSkeleton />
          </>
        }
      >
        <BoardView />
      </Suspense>
    </PermissionGate>
  );
}
