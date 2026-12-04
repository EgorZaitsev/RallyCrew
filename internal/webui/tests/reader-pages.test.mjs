import {test} from "node:test";
import assert from "node:assert/strict";
import {buildPages, visiblePages} from "../static/reader-pages.mjs";

const group = {
  distance:100, commands:["Левый 6","Не резать","Правый 3","Гребень","Опасно"],
  signs:["left-6","no-cut","right-3","crest","caution"],
  symbols:[[{id:"left-6"}],[{id:"no-cut",role:"modifier"}],[{id:"right-3"}],[{id:"crest"}],[{id:"caution",role:"modifier"}]],
  cueUnits:[0,2,3],cueStarts:[100,100,137,174,174]
};
const next = {distance:200,commands:["Прыжок","Камни","Правый 1"],cueUnits:[0,2],cueStarts:[200,200,243]};

test("page timing uses server distances and slices all parallel phrase arrays", () => {
  const pages=buildPages([group,next],2);
  assert.deepEqual(pages.map(p=>p.distance),[100,174,200]);
  assert.deepEqual(pages[0].commands,["Левый 6","Не резать","Правый 3"]);
  assert.deepEqual(pages[1].signs,["crest","caution"]);
  assert.deepEqual(pages[1].symbols,[[{id:"crest"}],[{id:"caution",role:"modifier"}]]);
  assert.deepEqual(buildPages([group,next],1).map(p=>p.distance),[100,137,174,200,243]);
});

test("the total budget can trim a preview without separating a warning", () => {
  const pages=buildPages([group,next],2);
  assert.deepEqual(visiblePages(pages,0,2,true).map(p=>p.commands),[["Левый 6","Не резать","Правый 3"]]);
  assert.deepEqual(visiblePages(pages,1,2,true).map(p=>p.commands),[["Гребень","Опасно"],["Прыжок","Камни"]]);
  assert.equal(visiblePages(pages,1,2,false).length,1);
  const full=buildPages([group,next],0);
  assert.deepEqual(visiblePages(full,0,0,true),[group,next]);
});

test("legacy books group modifiers with manoeuvres and interpolate or use 25 metres at the end", () => {
  const legacy = {...group,cueUnits:undefined,cueStarts:undefined};
  assert.deepEqual(buildPages([legacy,{...next,distance:250,cueUnits:undefined,cueStarts:undefined}],1).map(p=>p.distance),
    [100,150,200,250,275,300]);
  const leading = {distance:0,commands:["Сразу","Прыжок","Не резать","Правый"],symbols:[
    [{id:"into",role:"modifier"}],[{id:"jump"}],[{id:"no-cut",role:"modifier"}],[{id:"right-1"}]]};
  assert.deepEqual(buildPages([leading],1).map(p=>p.commands),[["Сразу","Прыжок","Не резать"],["Правый"]]);
  const withDistance={distance:25,commands:["100 м","Левый 6","Трамплин"],symbols:[
    [{id:"distance",value:"100"}],[{id:"left-6"}],[{id:"jump"}]]};
  assert.deepEqual(buildPages([withDistance],1).map(p=>p.commands),[["100 м","Левый 6"],["Трамплин"]]);
});
