/** BulkActions — confirm + bulk delete (SOLID: presentational). */
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Trash2 } from "lucide-react";
import { toast } from "sonner";
import { useT } from "@/lib/i18n";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";

export function BulkActions({ count, onBulkDelete }: { count: number; onBulkDelete: () => void | Promise<void> }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);

  async function run() {
    if (pending) return;
    setPending(true);
    try {
      await onBulkDelete();
      setOpen(false);
    } catch {
      // Keep the dialog open so the selection can be retried.
      toast.error(t("bulk.deleteFailed"));
    } finally {
      setPending(false);
    }
  }

  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (!pending) setOpen(next);
      }}
    >
      <AlertDialogTrigger asChild>
        <Button variant="destructive" size="sm">
          <Trash2 className="mr-1 size-4" /> {t("bulk.deleteSelected", { count })}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("bulk.confirmTitle")}</AlertDialogTitle>
          <AlertDialogDescription>{t("bulk.confirmBody", { count })}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={pending}>{t("common.cancel")}</AlertDialogCancel>
          <AlertDialogAction
            disabled={pending}
            aria-busy={pending}
            // Radix closes the dialog on click; keep it mounted until the request settles.
            onClick={(e) => {
              e.preventDefault();
              void run();
            }}
          >
            {pending ? `${t("bulk.confirm")}…` : t("bulk.confirm")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
