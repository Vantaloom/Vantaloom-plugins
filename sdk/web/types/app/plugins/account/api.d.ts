import "cordis"
export declare const ACCOUNT_SERVICE: "account";
export declare const ACCOUNT_SETTINGS_PAGES: {
    readonly account: "account";
    readonly subscription: "subscription";
};
export type AccountAuthStatus = "signed_out" | "signed_in" | "degraded";
export interface AccountUserView {
    id: string;
    name: string;
    email: string;
    isAdmin: boolean;
    twoFactorEnabled: boolean;
    createdAtUnixMs: number;
}
export interface KnownAccountView {
    accountKey: string;
    userId: string;
    name: string;
    email: string;
    hubEndpoint: string;
    isPrimary: boolean;
    isActive: boolean;
    requiresOnlineUnlock: boolean;
    lastActiveUnixMs: number;
}
export interface AccountLoginPrefill {
    email: string;
    hubEndpoint: string;
    mode: "unlock" | "add";
}
export interface QuotaWindowView {
    limitMicro: number;
    usedMicro: number;
    remainingMicro: number;
    resetsAtUnixMs: number;
}
export interface SubscriptionView {
    active: boolean;
    expired: boolean;
    planId: string;
    planName: string;
    startedAtUnixMs: number;
    expiresAtUnixMs: number;
    window5h: QuotaWindowView;
    window7d: QuotaWindowView;
    balanceMicro: number;
    balanceUsd: number;
}
export interface AccountViewState {
    revision: bigint;
    backendConnected: boolean;
    loading: boolean;
    status: AccountAuthStatus;
    hubEndpoint: string;
    hubRoute?: {
        direct: boolean;
        directRttMs: number;
        domainRttMs: number;
        reason: string;
    };
    user: AccountUserView | null;
    subscription: SubscriptionView | null;
    tokenSecretRef: string;
    lastSyncedUnixMs: number;
    lastError: string;
    activeAccountKey: string;
    primaryAccountKey: string;
    isPrimaryAccount: boolean;
    hardwareMachineId: string;
    knownAccounts: readonly KnownAccountView[];
    loginPrefill: AccountLoginPrefill | null;
}
export interface SignInResult {
    ok: boolean;
    twoFactorRequired: boolean;
    firstAccountMigrationRequired: boolean;
    pendingUser: AccountUserView | null;
    errorCode: string;
    errorMessage: string;
    retryAfterSeconds: number;
}
export interface SendCodeResult {
    ok: boolean;
    emailVerificationRequired: boolean;
    retryAfterSeconds: number;
    errorCode: string;
    errorMessage: string;
}
export interface ActionResult {
    ok: boolean;
    errorMessage?: string;
}
export interface AccountClientService {
    subscribe(listener: () => void): () => void;
    getState(): AccountViewState;
    setLoginPrefill(prefill: AccountLoginPrefill | null): void;
    setHubEndpoint(hubEndpoint: string): Promise<ActionResult>;
    signIn(params: {
        hubEndpoint?: string;
        email: string;
        password: string;
        totpCode?: string;
        confirmFirstAccountMigration?: boolean;
    }): Promise<SignInResult>;
    sendRegisterEmailCode(params: {
        hubEndpoint?: string;
        email: string;
    }): Promise<SendCodeResult>;
    registerAccount(params: {
        hubEndpoint?: string;
        name: string;
        email: string;
        password: string;
        emailCode?: string;
        confirmFirstAccountMigration?: boolean;
    }): Promise<SignInResult>;
    signOut(): Promise<void>;
    switchToPrimaryAccount(): Promise<ActionResult>;
    removeSecondaryAccount(accountKey: string): Promise<ActionResult>;
    refresh(forceRenewToken?: boolean): Promise<ActionResult>;
    changePassword(currentPassword: string, newPassword: string): Promise<ActionResult>;
    redeemCode(code: string): Promise<ActionResult>;
}
declare module "cordis" {
    interface Context {
        [ACCOUNT_SERVICE]: AccountClientService;
    }
}
export declare function useAccountService(): AccountClientService;
export declare function useAccountState(): AccountViewState;
