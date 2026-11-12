"use client";

import { KeyRound, Plus, SearchX } from "lucide-react";
import { useMemo, useState } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { EmptyState } from "@/components/shared/empty-state";
import { PageHeader } from "@/components/shared/page-header";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useSession } from "@/features/auth/components/session-provider";
import { useTransientMessage } from "@/hooks/use-transient-message";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useVaultList } from "../api/hooks";
import type { VaultItem } from "../api/schemas";
import { DeleteVaultDialog } from "./delete-vault-dialog";
import { RevealDialog } from "./reveal-dialog";
import { VaultFormDialog } from "./vault-form-dialog";
import { VaultList, VaultListSkeleton } from "./vault-list";

const ALL = "__all";

type Dialog =
  | { kind: "add" }
  | { kind: "edit"; item: VaultItem }
  | { kind: "delete"; item: VaultItem }
  | { kind: "reveal"; item: VaultItem; nonce: number }
  | null;

/** Every saved secret, masked. Owners add, change and delete them, and look at one only with a fresh code. */
export function VaultView() {
  const { can } = useSession();
  const canManage = can("vault.manage");
  const canReveal = can("vault.reveal");
  const [q, setQ] = useState("");
  const [category, setCategory] = useState("");
  const [dialog, setDialog] = useState<Dialog>(null);
  const [notice, showNotice] = useTransientMessage();
  const list = useVaultList({ q, category }, can("vault.view"));
  const close = () => setDialog(null);

  const categories = list.data?.categories;
  const categoryItems = useMemo(
    () => [{ value: ALL, label: "All categories" }, ...(categories ?? []).map((c) => ({ value: c, label: c }))],
    [categories],
  );
  const filtering = q !== "" || category !== "";
  const notConfigured = list.error instanceof ApiError && list.error.code === "VAULT_NOT_CONFIGURED";

  const add = canManage ? (
    <Button className="h-11 w-full px-4 sm:h-9 sm:w-auto" onClick={() => setDialog({ kind: "add" })}>
      <Plus aria-hidden strokeWidth={1.5} />
      Add to the Vault
    </Button>
  ) : undefined;

  return (
    <>
      <PageHeader title="Vault" description="Keys, logins and other secrets, locked away. Only owners can open this page." action={add} />
      <p role="status" aria-live="polite" className={notice ? "mb-4 border border-border bg-surface px-4 py-3 text-sm text-foreground" : "sr-only"}>
        {notice}
      </p>

      {notConfigured ? (
        <div className="border border-border">
          <EmptyState icon={KeyRound} title="The Vault is not switched on here yet" text="Its locking key is missing on this server. Once it is added, this page works." />
        </div>
      ) : (
        <>
          <div className="mb-5 flex flex-col gap-3 sm:mb-6 sm:flex-row sm:items-center">
            <DebouncedSearch value={q} onCommit={setQ} label="Search the Vault by name" placeholder="Search by name" className="sm:w-72" />
            <Select
              value={category === "" ? ALL : category}
              items={categoryItems}
              onValueChange={(v) => {
                if (v) setCategory(v === ALL ? "" : v);
              }}
            >
              <SelectTrigger aria-label="Filter by category" className="h-11 w-full text-base sm:h-9 sm:w-52 sm:text-sm">
                <SelectValue />
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false} className="min-w-52">
                {categoryItems.map((i) => (
                  <SelectItem key={i.value} value={i.value} className="min-h-10 sm:min-h-8">
                    {i.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {list.isPending ? (
            <VaultListSkeleton />
          ) : list.isError ? (
            <div className="border border-border">
              <EmptyState
                icon={KeyRound}
                title="The Vault did not load"
                text={errorMessage(list.error)}
                action={
                  <Button variant="outline" className="h-11 px-4 sm:h-9" onClick={() => void list.refetch()}>
                    Try again
                  </Button>
                }
              />
            </div>
          ) : list.data.items.length === 0 ? (
            <div className="border border-border">
              {filtering ? (
                <EmptyState
                  icon={SearchX}
                  title="Nothing matches"
                  text="Try another name or category."
                  action={
                    <Button
                      variant="outline"
                      className="h-11 px-4 sm:h-9"
                      onClick={() => {
                        setQ("");
                        setCategory("");
                      }}
                    >
                      Clear the search
                    </Button>
                  }
                />
              ) : (
                <EmptyState icon={KeyRound} title="Nothing is saved yet" text={canManage ? "Add the first key or login, and it is locked away straight away." : undefined} action={add} />
              )}
            </div>
          ) : (
            <VaultList
              items={list.data.items}
              canReveal={canReveal}
              canManage={canManage}
              onReveal={(item) => setDialog({ kind: "reveal", item, nonce: Date.now() })}
              onEdit={(item) => setDialog({ kind: "edit", item })}
              onDelete={(item) => setDialog({ kind: "delete", item })}
            />
          )}
        </>
      )}

      {dialog?.kind === "add" ? <VaultFormDialog categories={categories ?? []} onClose={close} onSaved={showNotice} /> : null}
      {dialog?.kind === "edit" ? <VaultFormDialog key={dialog.item.id} item={dialog.item} categories={categories ?? []} onClose={close} onSaved={showNotice} /> : null}
      {dialog?.kind === "delete" ? <DeleteVaultDialog key={dialog.item.id} item={dialog.item} onClose={close} onDeleted={showNotice} /> : null}
      {dialog?.kind === "reveal" ? <RevealDialog key={`${dialog.item.id}-${dialog.nonce}`} item={dialog.item} onClose={close} /> : null}
    </>
  );
}
