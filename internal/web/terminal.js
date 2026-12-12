// Interpret only terminal styles. Captured content always becomes text nodes.
function color(n) {
  if (n < 16) return ["#17232e","#ff7671","#75dea2","#ffcb69","#7fb7ff","#dda0ff","#7ce5de","#dee7ef",
                      "#859aa7","#ff9c94","#9af3ab","#ffe185","#91caff","#efc4ff","#84f8f5","#fff"][n];
  if (n >= 232) return "hsl(0 0% " + (8 + (n - 232) * 10) / 2.55 + "%)";
  n -= 16;
  const cube = [0,95,135,175,215,255];
  return "rgb(" + [Math.floor(n/36), Math.floor(n/6)%6, n%6].map(i => cube[i]).join(",") + ")";
}

function paint(screen, terminal, actions = []) {
  const nodes = document.createDocumentFragment();
  let style = {}, start = 0;
  function append(text) {
    if (!text) return;
    const span = document.createElement("span");
    span.textContent = text;
    Object.assign(span.style, style);
    nodes.append(span);
  }
  for (const match of screen.matchAll(/\x1b\[([0-9;]*)m/g)) {
    append(screen.slice(start, match.index));
    start = match.index + match[0].length;
    const codes = match[1].split(";").map(Number);
    for (let i = 0; i < codes.length; i++) {
      const c = codes[i];
      if (c === 0) style = {};
      if (c === 1) style.fontWeight = "bold";
      if (c === 2) style.opacity = ".7";
      if (c === 3) style.fontStyle = "italic";
      if (c === 4) style.textDecoration = "underline";
      if (c === 7) [style.color, style.backgroundColor] = [style.backgroundColor || "#101a21", style.color || "#e8f0f4"];
      if (c >= 30 && c <= 37) style.color = color(c-30);
      if (c >= 90 && c <= 97) style.color = color(c-82);
      if (c === 38 || c === 48) {
        const key = c === 38 ? "color" : "backgroundColor";
        const mode = codes[++i];
        if (mode === 5) style[key] = color(codes[++i]);
        if (mode === 2) {
          style[key] = "rgb(" + codes.slice(i+1,i+4).join(",") + ")";
          i += 3;
        }
      }
    }
  }
  append(screen.slice(start));
  // Render named OpenUI buttons as keyboard-accessible controls in the
  // playground. Recordings never supply actions and remain read-only.
  let index = 0;
  for (const node of nodes.children) {
    if (index === actions.length) break;
    const action = actions[index];
    const label = "[ " + action.label + " ]";
    if (node.textContent !== "  " + label && node.textContent !== "> " + label) continue;
    index++;
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.id = action.id;
    button.textContent = action.label;
    node.replaceWith(button);
  }
  terminal.replaceChildren(nodes);
}
