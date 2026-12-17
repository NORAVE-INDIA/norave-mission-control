import { BrandRule } from "@/components/brand/brand-rule";

export function PageHeader({ title, description, action }: { title: string; description?: string; action?: React.ReactNode }) {
  return (
    <div className="mb-6 flex flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end sm:justify-between lg:mb-8">
      {/* The words shrink first; the buttons move to their own line only when the words would get narrower than 20rem. */}
      <div className="flex min-w-0 flex-1 flex-col gap-1 sm:basis-80">
        <h1 className="font-luxe text-3xl break-words leading-tight font-normal text-foreground sm:text-4xl">{title}</h1>
        <BrandRule className="mt-1 max-w-24 text-foreground" />
        {description ? <p className="text-sm text-muted-foreground">{description}</p> : null}
      </div>
      {action ? <div className="max-w-full shrink-0">{action}</div> : null}
    </div>
  );
}
