export function unitStarts(group) {
  const starts = group.cueUnits;
  const count = group.commands.length;
  if (Array.isArray(starts) && starts[0] === 0 && starts.every((n,i) =>
    Number.isInteger(n) && n < count && (!i || starts[i-1] < n))) return starts;

  // Old hosts can supply symbols without command boundaries. The opening
  // qualifiers belong to the first manoeuvre, and trailing ones stay with it.
  const manoeuvres = [];
  for (let i=0; i<count; i++) {
    const tokens = group.symbols?.[i];
    if (!tokens?.length || tokens.some(s => s && s.role !== "modifier" && s.id !== "distance")) manoeuvres.push(i);
  }
  if (!manoeuvres.length) return group.commands.map((_,i) => i);
  manoeuvres[0] = 0;
  return manoeuvres;
}

function sliceUnits(group, units, start, end, distance) {
  const from = units[start], to = units[end] ?? group.commands.length;
  const page = {
    distance, commands:group.commands.slice(from,to),
    units:units.slice(start,end).map(n => n-from)
  };
  for (const key of ["signs","extras","symbols"]) {
    if (group[key]) page[key] = group[key].slice(from,to);
  }
  return page;
}

export function buildPages(groups, limit) {
  if (!limit) return groups;
  const pages = [];
  for (let i=0; i<groups.length; i++) {
    const group = groups[i], units = unitStarts(group);
    const next = groups[i+1]?.distance;
    const spacing = next === undefined ? 25 : (next-group.distance)/units.length;
    const starts = group.cueStarts;
    const timed = starts?.length === group.commands.length && units.every((phrase,j) =>
      Number.isFinite(starts[phrase]) && (!j || starts[phrase] > starts[units[j-1]]) &&
      (next === undefined || starts[phrase] < next));
    for (let j=0; j<units.length; j+=limit) {
      let distance = group.distance;
      if (j) distance = timed ? starts[units[j]] : group.distance + j*spacing;
      pages.push(sliceUnits(group,units,j,j+limit,distance));
    }
  }
  return pages;
}

export function visiblePages(pages, index, limit, previews) {
  const candidates = pages.slice(index,index+(previews ? 3 : 1));
  if (!limit) return candidates;
  const shown = [];
  let remaining = limit;
  for (const page of candidates) {
    if (page.units.length > remaining) {
      shown.push(sliceUnits(page,page.units,0,remaining,page.distance));
      break;
    }
    shown.push(page);
    remaining -= page.units.length;
    if (!remaining) break;
  }
  return shown;
}
