/** Form-level summary for server errors that have no field to render next to (F05). */
import { useT } from "@/lib/i18n";
import type { ServerErrorEntry } from "./apply-server-errors";

export function FormErrorSummary({ errors }: { errors: ServerErrorEntry[] }) {
  const t = useT();
  if (errors.length === 0) return null;
  return (
    <div
      data-slot="form-error-summary"
      role="alert"
      className="mb-4 rounded-md border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-destructive"
    >
      <p className="font-medium">{t("form.errorSummary")}</p>
      <ul className="mt-1 ml-4 list-disc space-y-0.5">
        {errors.map(({ field, message }) => (
          <li key={field}>{message}</li>
        ))}
      </ul>
    </div>
  );
}
