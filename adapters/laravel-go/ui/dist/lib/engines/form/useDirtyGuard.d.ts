export declare const UNSAVED_CHANGES_MESSAGE = "\u0415\u0441\u0442\u044C \u043D\u0435\u0441\u043E\u0445\u0440\u0430\u043D\u0451\u043D\u043D\u044B\u0435 \u0438\u0437\u043C\u0435\u043D\u0435\u043D\u0438\u044F. \u0423\u0439\u0442\u0438 \u0441\u043E \u0441\u0442\u0440\u0430\u043D\u0438\u0446\u044B?";
export interface DirtyGuard {
    /** Skip the prompt for the next navigation (the form's own submit). */
    bypassNext: () => void;
}
export declare function useDirtyGuard(dirty: boolean): DirtyGuard;
