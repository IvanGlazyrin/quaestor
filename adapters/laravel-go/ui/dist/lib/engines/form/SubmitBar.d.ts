export declare function SubmitBar({ processing, mode, submitLabel, cancelUrl, onCancel, baseUrl, }: {
    processing: boolean;
    mode: "create" | "edit" | "preview";
    submitLabel?: string;
    cancelUrl?: string;
    onCancel?: () => void;
    baseUrl?: string;
}): import("react").JSX.Element;
