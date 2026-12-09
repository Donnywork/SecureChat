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
  phase: "new" | "locked" | "open";
  self: Contact;
  contacts: Contact[];
  messages: Message[] | null;
  draft: { text: string; files: Attachment[] | null };
  active: string;
  minutes: number;
  theme: "light" | "dark";
  approvals: { token: string; candidate: Contact }[] | null;
}
export interface Selection {
  contacts: boolean;
  all: boolean;
  conversations: string[];
  attachments: boolean;
  drafts: boolean;
  settings: boolean;
}
export interface Summary {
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
  Lock(): Promise<void>;
  Activity(): Promise<void>;
  Select(id: string): Promise<void>;
  Text(id: string, text: string): Promise<void>;
  Remove(id: string, index: number, blob: string): Promise<void>;
  Trust(id: string, state: string, sign: string, kem: string): Promise<void>;
  Password(old: string, next: string, confirm: string): Promise<void>;
  Settings(minutes: number, theme: string): Promise<void>;
  Cancel(): Promise<void>;
  Estimate(s: Selection): Promise<Summary>;
  ChooseBackupDestination(): Promise<string>;
  Backup(password: string, s: Selection, destination: string): Promise<void>;
  ReviewRestore(password: string): Promise<Summary>;
  FinishRestore(accept: boolean): Promise<void>;
  CopyIdentity(): Promise<void>;
  ChooseIdentityFolder(): Promise<string>;
  ExportIdentity(location: "exports" | "downloads" | "chosen"): Promise<string>;
  AttachFiles(contact: string): Promise<string>;
  Post(contact: string): Promise<void>;
  ExportSelection(contact: string, ids: string[]): Promise<string>;
  Pick(): Promise<void>;
  Paste(text: string): Promise<string>;
  Decide(id: string, accept: boolean): Promise<void>;
  Preview(blob: string): Promise<string>;
  SaveAttachment(blob: string): Promise<void>;
}
declare global {
  interface Window {
    go: { main: { Desktop: API } };
    runtime: {
      EventsOn(event: string, fn: (...args: any[]) => void): () => void;
      OnFileDrop(fn: () => void, useTarget: boolean): void;
    };
  }
}
export const api = window.go.main.Desktop;
export const size = (n: number) =>
  n < 1024
    ? `${n} B`
    : n < 1024 * 1024
      ? `${Math.ceil(n / 1024)} KiB`
      : `${(n / 1048576).toFixed(1)} MiB`;
