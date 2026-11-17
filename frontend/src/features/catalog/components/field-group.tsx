/** A group of fields that all switch off together, while saving or in read only mode. Native disabling covers inputs, buttons and the dropdowns. */
export function FieldGroup({ disabled, children, className }: { disabled: boolean; children: React.ReactNode; className?: string }) {
  return (
    <fieldset disabled={disabled} className={`m-0 grid min-w-0 grid-cols-1 gap-4 border-0 p-0 ${className ?? ""}`}>
      {children}
    </fieldset>
  );
}
