import { useRef, useState, type Ref } from "react";
import { Menu, MenuItem } from "@mui/material";
import {
  Archive,
  ChevronUp,
  ContactRound,
  Fingerprint,
  Import,
  LockKeyhole,
  PanelLeft,
  Search,
  Settings2,
  SquarePen,
} from "lucide-react";
import type { Contact } from "./api";

export type Panel =
  "Contacts" | "My identity" | "Import" | "Settings" | "Backup" | "";
const profileActions = [
  ["My identity", Fingerprint],
  ["Contacts", ContactRound],
  ["Settings", Settings2],
  ["Backup", Archive],
] as const;

export function SidebarToggle({
  expanded,
  toggle,
  buttonRef,
}: {
  expanded: boolean;
  toggle: () => void;
  buttonRef: Ref<HTMLButtonElement>;
}) {
  const label = expanded ? "Collapse sidebar" : "Expand sidebar";
  return (
    <button
      className="icon-button sidebar-toggle"
      ref={buttonRef}
      aria-label={label}
      title={label}
      aria-controls="chat-sidebar"
      aria-expanded={expanded}
      onClick={toggle}
    >
      <PanelLeft />
    </button>
  );
}

export function Sidebar({
  recovery,
  self,
  contacts,
  active,
  label,
  choose,
  open,
  lock,
  hidden,
  toggle,
  toggleRef,
}: {
  recovery?: boolean;
  self: Contact;
  contacts: Contact[];
  active: string;
  label: (c: Contact) => string;
  choose: (id: string) => void;
  open: (panel: Panel) => void;
  lock: () => void;
  hidden: boolean;
  toggle: () => void;
  toggleRef: Ref<HTMLButtonElement>;
}) {
  const [query, search] = useState("");
  const [searchOpen, setSearchOpen] = useState(false);
  const searchButton = useRef<HTMLButtonElement>(null);
  const [anchor, setAnchor] = useState<HTMLButtonElement | null>(null);
  const visible = contacts.filter((c) =>
    label(c).toLowerCase().includes(query.trim().toLowerCase()),
  );
  return (
    <aside id="chat-sidebar" hidden={hidden} aria-label="Workspace navigation">
      <div className="rail-toolbar">
        <div className="rail-title">Secure Chat</div>
        <button
          className="icon-button"
          ref={searchButton}
          aria-label="Search chats"
          title="Search chats"
          aria-expanded={searchOpen}
          aria-controls={searchOpen ? "chat-filter" : undefined}
          onClick={() => {
            search("");
            setSearchOpen(!searchOpen);
          }}
        >
          <Search />
        </button>
        {!hidden && (
          <SidebarToggle expanded toggle={toggle} buttonRef={toggleRef} />
        )}
      </div>
      {searchOpen && (
        <div className="rail-search">
          <input
            id="chat-filter"
            type="search"
            autoFocus
            aria-label="Find conversation"
            placeholder="Search chats"
            value={query}
            onChange={(e) => search(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                e.preventDefault();
                search("");
                setSearchOpen(false);
                searchButton.current?.focus();
              }
            }}
          />
        </div>
      )}
      <div className="rail-actions">
        <button disabled={recovery} onClick={() => open("Contacts")}>
          <SquarePen />
          New chat
        </button>
        <button disabled={recovery} onClick={() => open("Import")}>
          <Import />
          Import
        </button>
      </div>
      <div className="rail-heading">Conversations</div>
      <nav aria-label="Conversations">
        {visible.map((c) => (
          <button
            key={c.id}
            aria-current={active === c.id ? "page" : undefined}
            onClick={() => choose(c.id)}
          >
            <span>{label(c)}</span>
            {c.new > 0 && <small aria-label={`${c.new} unread`}>{c.new}</small>}
          </button>
        ))}
        {!visible.length && (
          <p className="no-matches">
            {query ? "No matching chats" : "No chats yet"}
          </p>
        )}
      </nav>
      <footer className="profile-footer">
        <button
          className="profile-action"
          aria-label="Profile menu"
          aria-haspopup="menu"
          aria-expanded={!!anchor}
          onClick={(e) => setAnchor(e.currentTarget)}
        >
          <span className="profile-initial" aria-hidden="true">
            {Array.from(self.name)[0]}
          </span>
          <span className="profile-name">{self.name}</span>
          <ChevronUp size={16} />
        </button>
      </footer>
      <Menu
        anchorEl={anchor}
        open={!!anchor}
        onClose={() => setAnchor(null)}
        anchorOrigin={{ vertical: "top", horizontal: "left" }}
        transformOrigin={{ vertical: "bottom", horizontal: "left" }}
      >
        {profileActions.map(([name, Icon]) => (
          <MenuItem
            key={name}
            disabled={recovery && name !== "Backup"}
            onClick={() => {
              setAnchor(null);
              open(name);
            }}
          >
            <Icon size={16} />
            {name}
          </MenuItem>
        ))}
        <MenuItem
          divider={false}
          onClick={() => {
            setAnchor(null);
            lock();
          }}
        >
          <LockKeyhole size={16} />
          Lock vault
        </MenuItem>
      </Menu>
    </aside>
  );
}
