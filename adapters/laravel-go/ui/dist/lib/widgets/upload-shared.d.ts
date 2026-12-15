export declare const DEFAULT_UPLOAD_URL = "/admin/upload";
/** POST one file to the upload endpoint and return the stored path/URL. */
export declare function uploadOne(url: string, file: File, disk?: string): Promise<string>;
/** Add ?resource= so the backend can enforce the resource's manage permission. */
export declare function withResource(url: string, resource?: string): string;
