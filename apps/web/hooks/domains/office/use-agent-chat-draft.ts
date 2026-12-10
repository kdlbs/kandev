import { useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { getSessionStorage, removeSessionStorage, setSessionStorage } from "@/lib/local-storage";
import { generateUUID } from "@/lib/uuid";

type Draft = { text: string; project: string; submissionId?: string };
const empty: Draft = { text: "", project: "" };

function readDraft(key: string): Draft {
  const saved = getSessionStorage<Draft | string>(key, empty);
  return typeof saved === "string" ? { ...empty, text: saved } : saved;
}

export function useAgentChatDraft(path: string) {
  const user = useAppStore((s) => s.auth.user?.id ?? "local");
  const key = `kandev.officeAgentChatDraft:${user}:${path}`;
  const [entry, setEntry] = useState(() => ({ key, data: readDraft(key) }));
  const draft = entry.key === key ? entry.data : readDraft(key);

  function save(data: Draft) {
    setEntry({ key, data });
    if (data.text || data.project) setSessionStorage(key, data);
    else removeSessionStorage(key);
  }

  function submission(project: string) {
    const id = (draft.project === project && draft.submissionId) || generateUUID();
    save({ ...draft, project, submissionId: id });
    return { submission_id: id, project_id: project, body: draft.text.trim() };
  }

  function acknowledge(id: string) {
    // A previous page's response must not clear a draft edited since navigation.
    const saved = readDraft(key);
    if (saved.submissionId === id) setSessionStorage(key, { text: "", project: saved.project });
    setEntry((current) =>
      current.key === key && current.data.submissionId === id
        ? { key, data: { text: "", project: current.data.project } }
        : current,
    );
  }
  return {
    draft: draft.text,
    project: draft.project,
    setDraft: (text: string) => save({ text, project: draft.project }),
    setProject: (project: string) => save({ text: draft.text, project }),
    submission,
    acknowledge,
  };
}
