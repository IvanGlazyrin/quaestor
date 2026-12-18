/** SubmitBar — submit + cancel (SOLID: presentational). */
import { Button } from "@/components/ui/button";
import { useT } from "@/lib/i18n";

export function SubmitBar({
  processing,
  mode,
  submitLabel,
  cancelUrl,
  onCancel,
  baseUrl,
}: {
  processing: boolean;
  mode: "create" | "edit" | "preview";
  submitLabel?: string;
  cancelUrl?: string;
  onCancel?: () => void;
  baseUrl?: string;
}) {
  const t = useT();
  return (
    <div className="flex items-center gap-2">
      <Button type="submit" disabled={processing}>
        {processing ? t("common.saving") : (submitLabel ?? (mode === "edit" ? t("common.save") : t("common.create")))}
      </Button>
      {cancelUrl && (
        <Button
          type="button"
          variant="outline"
          onClick={onCancel ?? (() => (window.location.href = cancelUrl ?? baseUrl ?? "/"))}
        >
          {t("common.cancel")}
        </Button>
      )}
    </div>
  );
}
