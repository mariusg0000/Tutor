// WHAT: Builds a bounded unified diff of two source snapshots for automatic Tutor run-report evidence.
// HOW: Splits both texts into lines, aligns them with an LCS table, and groups the changes into three-context hunks that merge when they touch.
export function unifiedDiff(oldText: string, newText: string): string {
  const oldLines = splitLines(oldText);
  const newLines = splitLines(newText);
  const ops = diffOps(oldLines, newLines);
  if (!ops.some((op) => op !== " ")) {
    return "";
  }
  const hunks = groupHunks(ops, oldLines, newLines);
  const lines = ["--- main.py", "+++ main.py"];
  for (const hunk of hunks) {
    lines.push(`@@ -${hunk.oldStart},${hunk.oldCount} +${hunk.newStart},${hunk.newCount} @@`);
    lines.push(...hunk.prefixedLines);
  }
  return lines.join("\n");
}

function splitLines(text: string): string[] {
  const lines = text.split(/\r?\n/);
  if (text.endsWith("\n")) {
    lines.pop();
  }
  return lines;
}

function diffOps(oldLines: string[], newLines: string[]): string[] {
  const oldCount = oldLines.length;
  const newCount = newLines.length;
  const lengths: number[][] = Array.from(
    { length: oldCount + 1 },
    () => new Array<number>(newCount + 1).fill(0),
  );
  for (let i = oldCount - 1; i >= 0; i--) {
    for (let j = newCount - 1; j >= 0; j--) {
      lengths[i][j] = oldLines[i] === newLines[j]
        ? lengths[i + 1][j + 1] + 1
        : Math.max(lengths[i + 1][j], lengths[i][j + 1]);
    }
  }
  const ops: string[] = [];
  let i = 0;
  let j = 0;
  while (i < oldCount && j < newCount) {
    if (oldLines[i] === newLines[j]) {
      ops.push(" ");
      i++;
      j++;
    } else if (lengths[i + 1][j] >= lengths[i][j + 1]) {
      ops.push("-");
      i++;
    } else {
      ops.push("+");
      j++;
    }
  }
  while (i < oldCount) {
    ops.push("-");
    i++;
  }
  while (j < newCount) {
    ops.push("+");
    j++;
  }
  return ops;
}

type Hunk = {
  oldStart: number;
  oldCount: number;
  newStart: number;
  newCount: number;
  prefixedLines: string[];
};

function groupHunks(ops: string[], oldLines: string[], newLines: string[]): Hunk[] {
  const ranges: Array<{ start: number; end: number }> = [];
  let runStart = -1;
  let runEnd = -1;
  const closeRun = () => {
    if (runStart === -1) {
      return;
    }
    const start = Math.max(0, runStart - 3);
    const end = Math.min(ops.length, runEnd + 4);
    const last = ranges[ranges.length - 1];
    if (last !== undefined && start <= last.end) {
      last.end = end;
    } else {
      ranges.push({ start, end });
    }
    runStart = -1;
    runEnd = -1;
  };
  ops.forEach((op, index) => {
    if (op !== " ") {
      if (runStart === -1) {
        runStart = index;
      }
      runEnd = index;
    } else if (runStart !== -1) {
      closeRun();
    }
  });
  closeRun();
  return ranges.map((range) => hunkToOutput(range, ops, oldLines, newLines));
}

function hunkToOutput(
  range: { start: number; end: number },
  ops: string[],
  oldLines: string[],
  newLines: string[],
): Hunk {
  const { start, end } = range;
  let oldBefore = 0;
  let newBefore = 0;
  let oldIndex = 0;
  let newIndex = 0;
  for (let i = 0; i < start; i++) {
    if (ops[i] === "+") {
      newIndex++;
    } else {
      oldIndex++;
    }
  }
  newBefore = newIndex;
  oldBefore = oldIndex;
  let oldCount = 0;
  let newCount = 0;
  const prefixedLines: string[] = [];
  for (let i = start; i < end; i++) {
    if (ops[i] === "+") {
      newCount++;
      prefixedLines.push(`+${newLines[newIndex]}`);
      newIndex++;
    } else if (ops[i] === "-") {
      oldCount++;
      prefixedLines.push(`-${oldLines[oldIndex]}`);
      oldIndex++;
    } else {
      oldCount++;
      newCount++;
      prefixedLines.push(` ${oldLines[oldIndex]}`);
      oldIndex++;
      newIndex++;
    }
  }
  return {
    oldStart: oldCount === 0 ? oldBefore : oldBefore + 1,
    oldCount,
    newStart: newCount === 0 ? newBefore : newBefore + 1,
    newCount,
    prefixedLines,
  };
}
