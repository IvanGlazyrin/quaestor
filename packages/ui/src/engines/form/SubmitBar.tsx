/** SubmitBar — submit + cancel (SOLID: presentational). */
import { Button } from "@/components/ui/button";

export function SubmitBar({
  processing, mode, submitLabel, cancelUrl, onCancel, baseUrl,
}: { processing: boolean; mode: "create" | "edit" | "preview"; submitLabel?: string; cancelUrl?: string; onCancel?: () => void; baseUrl?: string }) {
  return (
    <div className="flex items-center gap-2">
      <Button type="submit" disabled={processing}>
        {processing ? "Сохранение…" : submitLabel ?? (mode === "edit" ? "Сохранить" : "Создать")}
      </Button>
      {cancelUrl && (
        <Button type="button" variant="outline" onClick={onCancel ?? (() => (window.location.href = cancelUrl ?? baseUrl ?? "/"))}>
          Отмена
        </Button>
      )}
    </div>
  );
}
