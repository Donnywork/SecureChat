import { Call } from "@wailsio/runtime";

// Return a callback for changes to the shared UI after an asynchronous call.
// Locking invalidates the action before its result can be applied.
export type Run = (
  action: (saveError: string | null) => Promise<void | (() => void)>,
  cancellable?: boolean,
) => Promise<void>;

export interface Contact {
  id: string;
  name: string;
  sign_fp: string;
  kem_fp: string;
  trust: string;
  latest: string;
  new: number;
}
export interface Attachment {
  name: string;
  size: number;
  blob: string;
}
export interface Message {
  missingEnvelope?: boolean;
  id: string;
  sender: string;
  created: string;
  imported: string;
  exported: string;
  state: string;
  sign_fp: string;
  text: string;
  files: Attachment[] | null;
}
export interface View {
  recovery?: boolean;
  startRestore?: boolean;
  phase: "new" | "locked" | "open";
  self: Contact;
  contacts: Contact[];
  messages: Message[] | null;
  draft: { text: string; files: Attachment[] | null };
  active: string;
  minutes: number;
  theme: "system" | "light" | "dark";
  approvals: { token: string; candidate: Contact }[] | null;
  backupReviewed: boolean;
  backupRevision: string;
  restoreWarning?: string;
}
type FileChoice = { contact: string; blob: string };
export interface Selection {
  contacts: boolean;
  all: boolean;
  conversations: string[];
  attachments: boolean;
  pickedFiles: FileChoice[];
  omitEnvelopes: FileChoice[];
  revision?: string;
  drafts: boolean;
  settings: boolean;
}
export interface BackupFile extends Attachment {
  contact: string;
  draft: boolean;
}
export interface BackupCatalog {
  missingEnvelopes?: FileChoice[];
  revision: string;
  files: BackupFile[] | null;
  conversationBytes: Record<string, number>;
  unknownSizes?: Record<string, boolean>;
}
export interface Summary {
  streamedText?: boolean;
  missingExports?: { contact: string; created: string }[];
  attachments: number;
  revision: string;
  conversationBytes?: Record<string, number>;
  name: string;
  contacts: number;
  messages: number;
  drafts: number;
  files: number;
  bytes: number;
}
interface API {
  State(): Promise<View>;
  Open(
    name: string,
    password: string,
    confirm: string,
    create: boolean,
  ): Promise<void>;
  ChooseVault(): Promise<void>;
  StartRestore(profile: string): Promise<void>;
  Lock(): Promise<void>;
  Activity(): Promise<void>;
  Select(id: string): Promise<void>;
  Text(id: string, text: string): Promise<void>;
  Remove(id: string, index: number, blob: string): Promise<void>;
  Trust(id: string, state: string, sign: string, kem: string): Promise<void>;
  Password(old: string, next: string, confirm: string): Promise<string>;
  Settings(minutes: number, theme: string): Promise<void>;
  Cancel(): Promise<void>;
  BackupCatalog(conversations: string[] | null): Promise<BackupCatalog>;
  BackupThumbnail(blob: string): Promise<string>;
  Estimate(s: Selection): Promise<Summary>;
  ReviewBackup(s: Selection): Promise<Summary>;
  ChooseBackupDestination(): Promise<string>;
  Backup(password: string, s: Selection, destination: string): Promise<void>;
  ReviewRestore(password: string): Promise<Summary>;
  FinishRestore(accept: boolean): Promise<void>;
  CopyIdentity(): Promise<void>;
  ChooseIdentityFolder(): Promise<string>;
  ExportIdentity(location: "exports" | "downloads" | "chosen"): Promise<string>;
  AttachFiles(contact: string): Promise<string>;
  Post(contact: string, text: string, files: Attachment[]): Promise<void>;
  ExportSelection(contact: string, ids: string[]): Promise<string>;
  Pick(): Promise<void>;
  Paste(text: string): Promise<string>;
  Decide(id: string, accept: boolean): Promise<void>;
  Preview(blob: string): Promise<string>;
  SaveAttachment(blob: string): Promise<void>;
}
function bind<K extends keyof API>(method: K) {
  return (...args: Parameters<API[K]>) =>
    Call.ByName(`main.Desktop.${method}`, ...args);
}

export const api: API = {
  State: bind("State"),
  Open: bind("Open"),
  ChooseVault: bind("ChooseVault"),
  StartRestore: bind("StartRestore"),
  Lock: bind("Lock"),
  Activity: bind("Activity"),
  Select: bind("Select"),
  Text: bind("Text"),
  Remove: bind("Remove"),
  Trust: bind("Trust"),
  Password: bind("Password"),
  Settings: bind("Settings"),
  Cancel: bind("Cancel"),
  BackupCatalog: bind("BackupCatalog"),
  BackupThumbnail: bind("BackupThumbnail"),
  Estimate: bind("Estimate"),
  ReviewBackup: bind("ReviewBackup"),
  ChooseBackupDestination: bind("ChooseBackupDestination"),
  Backup: bind("Backup"),
  ReviewRestore: bind("ReviewRestore"),
  FinishRestore: bind("FinishRestore"),
  CopyIdentity: bind("CopyIdentity"),
  ChooseIdentityFolder: bind("ChooseIdentityFolder"),
  ExportIdentity: bind("ExportIdentity"),
  AttachFiles: bind("AttachFiles"),
  Post: bind("Post"),
  ExportSelection: bind("ExportSelection"),
  Pick: bind("Pick"),
  Paste: bind("Paste"),
  Decide: bind("Decide"),
  Preview: bind("Preview"),
  SaveAttachment: bind("SaveAttachment"),
};
export const size = (n: number) =>
  n < 1024
    ? `${n} B`
    : n < 1024 * 1024
      ? `${Math.ceil(n / 1024)} KiB`
      : `${(n / 1048576).toFixed(1)} MiB`;
