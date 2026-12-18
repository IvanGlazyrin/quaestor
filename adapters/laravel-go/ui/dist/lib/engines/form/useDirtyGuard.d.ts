export interface DirtyGuard {
    /** Skip the prompt for the next navigation (the form's own submit). */
    bypassNext: () => void;
}
export declare function useDirtyGuard(dirty: boolean): DirtyGuard;
