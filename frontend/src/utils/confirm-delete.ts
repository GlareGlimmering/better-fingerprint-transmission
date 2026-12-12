import { ElMessageBox } from "element-plus";

export async function confirmDelete(
  t: (key: string, named: Record<string, string>) => string,
  label: string,
  name: string
): Promise<boolean> {
  try {
    await ElMessageBox.confirm(t("xray.deleteConfirm", { name }), label, {
      customClass: "hui-delete-confirm",
      confirmButtonClass: "hui-delete-button",
      confirmButtonText: label,
      cancelButtonText: t("common.cancel", {}),
      closeOnClickModal: true,
      autofocus: false,
    });
    return true;
  } catch {
    return false;
  }
}
