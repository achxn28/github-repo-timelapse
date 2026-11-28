"use client";

import { hierarchy, treemap } from "d3-hierarchy";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { CSSProperties } from "react";
import { bytes } from "./api";
import type { Directory, FileNode } from "./api";

type Node = { directory: Directory } | { file: FileNode };

const imageExtension = /\.(?:apng|avif|bmp|gif|heic|heif|ico|jpe?g|jxl|png|psd|svgz?|tiff?|webp)$/i;

function isImage(file: FileNode) {
  return imageExtension.test(file.name);
}

export function nonImageTotals(directory: Directory) {
  let count = 0;
  let size = 0;
  for (const file of directory.files ?? []) {
    if (!isImage(file)) {
      count++;
      size += file.size;
    }
  }
  for (const child of directory.directories ?? []) {
    const totals = nonImageTotals(child);
    count += totals.count;
    size += totals.size;
  }
  return { count, size };
}

const colors: Record<string, string> = {
  Go: "#72cadc", TypeScript: "#91b9ff", JavaScript: "#dfc281", Python: "#98c6a1",
  Markdown: "#b1bfcf", Rust: "#e4a792", Shell: "#a9bc83", CSS: "#c6a8de",
  HTML: "#e3a090", JSON: "#a8bdd6", C: "#a6aed6", "C++": "#a3c4ba",
};
const palette = ["#a0c1d9", "#c1b6de", "#b7c39d", "#d5ad9d", "#a5cbbf"];

export function languageColor(language = "Unclassified") {
  if (language === "Unclassified") return "#a2adbe";
  if (Object.hasOwn(colors, language)) return colors[language];
  let hash = 0;
  for (const letter of language) hash = (hash * 31 + letter.charCodeAt(0)) >>> 0;
  return palette[hash % palette.length];
}

export default function Treemap({
  directory, inspectFile, inspectDirectory, selectedFile, commitHash, showImages,
}: {
  directory: Directory;
  inspectFile: (file: FileNode) => void;
  inspectDirectory: (directory: Directory) => void;
  selectedFile?: FileNode;
  commitHash: string;
  showImages: boolean;
}) {
  const container = useRef<HTMLDivElement>(null);
  const [{ width, height }, setSize] = useState({ width: 900, height: 520 });
  useEffect(() => {
    const element = container.current;
    if (!element) return;
    const observer = new ResizeObserver(([entry]) => {
      setSize({ width: Math.max(1, entry.contentRect.width), height: Math.max(1, entry.contentRect.height) });
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

  const nodes = useMemo(() => {
    if (!directory.size) return [];
    const root = hierarchy<Node>({ directory }, (node) => "directory" in node ? [
      ...(node.directory.directories ?? []).map((directory) => ({ directory })),
      ...(node.directory.files ?? []).filter((file) => showImages || !isImage(file)).map((file) => ({ file })),
    ] : undefined)
      .sum((node) => "file" in node ? node.file.size : 0)
      .sort((a, b) => (b.value ?? 0) - (a.value ?? 0));
    if (!root.value) return [];
    return treemap<Node>().size([width, height]).paddingInner(2)
      .paddingOuter((node) => node.depth === 0 ? 0 : 2)
      .paddingTop((node) => node.depth > 0 ? 18 : 0)(root)
      .descendants().slice(1);
  }, [directory, width, height, showImages]);

  const files = useMemo(() => nodes.flatMap((node) => "file" in node.data ? [{
    file: node.data.file, left: node.x0, top: node.y0, width: node.x1 - node.x0, height: node.y1 - node.y0,
  }] : []), [nodes]);
  const previous = useRef({ path: directory.path, files, showImages });
  const [exits, setExits] = useState<typeof files>([]);
  useLayoutEffect(() => {
    const before = previous.current;
    previous.current = { path: directory.path, files, showImages };
    const current = new Set(files.map(({ file }) => file.id));
    const removed = before.path === directory.path && before.showImages === showImages
      ? before.files.filter(({ file }) => !current.has(file.id)) : [];
    setExits(removed);
    if (removed.length) {
      const timer = window.setTimeout(() => setExits([]), 190);
      return () => window.clearTimeout(timer);
    }
  }, [directory.path, files, showImages]);

  return <div ref={container} className="treemap" aria-label="Repository treemap">
    {!nodes.length && <p className="map-empty">
      {showImages ? "This directory has no files with a positive byte size." : "No non-image files with a positive byte size to display."}
      {" Its entries are available in the inspector."}
    </p>}
    {nodes.map((node) => {
      const w = node.x1 - node.x0;
      const h = node.y1 - node.y0;
      if (!node.value || w < 1 || h < 1) return null;
      const style: CSSProperties = { left: node.x0, top: node.y0, width: w, height: h };
      if ("directory" in node.data) {
        const dir = node.data.directory;
        return <div className="map-directory" style={style} key={"dir:" + dir.path}>
          {w > 28 && h > 16 && <button type="button" tabIndex={-1} title={dir.path}
            onClick={() => inspectDirectory(dir)}>{dir.name}/</button>}
        </div>;
      }
      const file = node.data.file;
      return <button type="button" tabIndex={-1} className="map-file"
        aria-pressed={selectedFile === file}
        title={file.path + " · " + bytes(file.size)} key={file.id}
        data-change={file.updatedIn === commitHash ? file.lastChange : undefined}
        style={{ ...style, backgroundColor: languageColor(file.language) }} onClick={() => inspectFile(file)}>
        {w > 48 && h > 28 && <span>{file.name}</span>}
        {w > 75 && h > 55 && <small>{bytes(file.size)}</small>}
      </button>;
    })}
    {exits.filter((tile) => tile.width >= 1 && tile.height >= 1).map(({file, ...style}) =>
      <div className="map-file map-exit" key={"exit:" + file.id} aria-hidden="true"
        style={{ ...style, backgroundColor: languageColor(file.language) }}/>)}
  </div>;
}
