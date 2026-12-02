type Tone = "field" | "level" | "warning" | "error" | "message" | "address" | "value";

interface LogPart {
  text: string;
  tone?: Tone;
}

function levelTone(level: string): Tone {
  if (/^(?:fatal|panic|error|rejected)$/i.test(level)) return "error";
  if (/^warn(?:ing)?$/i.test(level)) return "warning";
  return "level";
}

function valueTone(key: string, value: string): Tone {
  if (key === "level") return levelTone(value.replace(/^"|"$/g, ""));
  if (key === "msg" || key === "message") return "message";
  if (key === "error") return "error";
  if (/^(?:addr|reqAddr|ip|clientIP|remoteIP|remoteAddr|destination)$/i.test(key)) return "address";
  return "value";
}

export function logParts(line: string): LogPart[] {
  const access = /^(.*? from )(\S+)( )(\w+)( (?:tcp|udp):)(\S+)( \[HY2_IN -> )(.*?)(\] user: )(.*)$/.exec(line);
  if (access) {
    return [
      { text: access[1] }, { text: access[2], tone: "address" },
      { text: access[3] }, { text: access[4], tone: levelTone(access[4]) },
      { text: access[5] }, { text: access[6], tone: "address" },
      { text: access[7] }, { text: access[8], tone: "value" },
      { text: access[9] }, { text: access[10], tone: "value" },
    ];
  }

  const parts: LogPart[] = [];
  let offset = 0;
  const fields = /("([\w.-]+)")(\s*:\s*)("(?:[^"\\]|\\.)*"|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?|true|false|null)/g;
  for (const match of line.matchAll(fields)) {
    const start = match.index ?? 0;
    parts.push(
      { text: line.slice(offset, start) },
      { text: match[1], tone: "field" },
      { text: match[3] },
      { text: match[4], tone: valueTone(match[2], match[4]) }
    );
    offset = start + match[0].length;
  }
  parts.push({ text: line.slice(offset) });
  return parts;
}
