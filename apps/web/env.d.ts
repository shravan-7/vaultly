/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** The API's address, set when the app is built (lib/api-base-url.ts). */
  readonly VITE_API_URL?: string;
}
