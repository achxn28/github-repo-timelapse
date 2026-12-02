export type Job = {
  jobId: string;
  status: "running" | "complete" | "failed";
  stage: string;
  analysisId?: string;
  error?: string;
};

export type SavedRepository = {
  repository: string;
  branch: string;
  tip: string;
  checkedAt: string;
};

export type Repository = SavedRepository & { analysisId: string; commitCount: number };

export type Commit = {
  index: number;
  hash: string;
  author: string;
  authoredAt: string;
  message: string;
};

export type FileNode = {
  id: string;
  updatedIn: string;
  lastChange: "added" | "modified" | "renamed";
  name: string;
  path: string;
  objectId: string;
  mode: string;
  size: number;
  language?: string;
  binary: boolean;
};

export type Directory = {
  name: string;
  path: string;
  size: number;
  directories?: Directory[];
  files?: FileNode[];
};

export function countFiles(directory: Directory): number {
  return (directory.files?.length ?? 0) + (directory.directories ?? [])
    .reduce((total, child) => total + countFiles(child), 0);
}

export type ChangeCounts = { added: number; modified: number; deleted: number; renamed: number };

export type TreeState = {
  index: number;
  fileCount: number;
  tree: Directory;
  commit: Commit;
  statistics: {
    directoryCount: number;
    languageBytes: Record<string, number>;
    changes: ChangeCounts;
  };
};

export type HistoryPoint = { fileCount: number; size: number };
export type TreeBranch = { path: string; peakFiles: number };
export type HistoryStatistics = {
  commitCount: number;
  recordedAuthors: number;
  historySpanSeconds: number;
  series: HistoryPoint[];
  treeBranches: TreeBranch[];
  peakRootFiles: number;
};

export async function api<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch("/api" + path, { cache: "no-store", ...options });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Error(body?.error ?? "The analysis server returned HTTP " + response.status + ".");
  }
  return response.json();
}

export function errorText(error: unknown) {
  return error instanceof Error ? error.message : "The request failed.";
}

export function bytes(size: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let unit = 0;
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024;
    unit++;
  }
  return new Intl.NumberFormat("en-US", { maximumFractionDigits: unit ? 1 : 0 })
    .format(size) + " " + units[unit];
}
