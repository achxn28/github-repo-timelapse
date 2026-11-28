"use client";

import { hierarchy, treemap } from "d3-hierarchy";
import { useEffect, useMemo, useRef, useState } from "react";
import type { CSSProperties } from "react";
import { bytes } from "./api";
import type { Directory, FileNode } from "./api";

type Node = { directory: Directory } | { file: FileNode };

const colors: Record<string, string> = {
  Go: "#72cadc", TypeScript: "#91b9ff", JavaScript: "#dfc281", Python: "#98c6a1",
  Markdown: "#b1bfcf", Rust: "#e4a792", Shell: "#a9bc83", CSS: "#c6a8de",
  HTML: "#e3a090", JSON: "#a8bdd6", C: "#a6aed6", "C++": "#a3c4ba",
};
const palette = ["#a0c1d9", "#c1b6de", "#b7c39d", "#d5ad9d", "#a5cbbf"];

function color(file: FileNode) {
  if (!file.language) return "#a2adbe";
  if (Object.hasOwn(colors, file.language)) return colors[file.language];
  let hash = 0;
  for (const letter of file.language) hash = (hash * 31 + letter.charCodeAt(0)) >>> 0;
  return palette[hash % palette.length];
}

export default function Treemap({
  directory, inspectFile, inspectDirectory, selectedFile,
}: {
  directory: Directory;
  inspectFile: (file: FileNode) => void;
  inspectDirectory: (directory: Directory) => void;
  selectedFile?: FileNode;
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
      ...(node.directory.files ?? []).map((file) => ({ file })),
    ] : undefined)
      .sum((node) => "file" in node ? node.file.size : 0)
      .sort((a, b) => (b.value ?? 0) - (a.value ?? 0));
    return treemap<Node>().size([width, height]).paddingInner(2)
      .paddingOuter((node) => node.depth === 0 ? 0 : 2)
      .paddingTop((node) => node.depth > 0 ? 18 : 0)(root)
      .descendants().slice(1);
  }, [directory, width, height]);

  return <div ref={container} className="treemap" aria-label="Repository treemap">
    {!directory.size && <p className="map-empty">This directory has no files with a positive byte size. Its entries are available in the inspector.</p>}
    {nodes.map((node, index) => {
      const w = node.x1 - node.x0;
      const h = node.y1 - node.y0;
      if (w < 1 || h < 1) return null;
      const style: CSSProperties = { left: node.x0, top: node.y0, width: w, height: h };
      if ("directory" in node.data) {
        const dir = node.data.directory;
        return <div className="map-directory" style={style} key={index}>
          {w > 28 && h > 16 && <button type="button" tabIndex={-1} title={dir.path}
            onClick={() => inspectDirectory(dir)}>{dir.name}/</button>}
        </div>;
      }
      const file = node.data.file;
      return <button type="button" tabIndex={-1} className="map-file"
        aria-pressed={selectedFile === file}
        title={file.path + " · " + bytes(file.size)} key={index}
        style={{ ...style, backgroundColor: color(file) }} onClick={() => inspectFile(file)}>
        {w > 48 && h > 28 && <span>{file.name}</span>}
        {w > 75 && h > 55 && <small>{bytes(file.size)}</small>}
      </button>;
    })}
  </div>;
}
