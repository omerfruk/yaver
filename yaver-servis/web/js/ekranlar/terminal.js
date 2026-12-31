// Mac'teki terminal oturumları. Akış terminal/kapak.js'te, xterm.js'e özgü her şey
// terminal/xterm-ekrani.js'tedir.

import { terminalKapagi } from "../terminal/kapak.js";
import { terminalEkraniKur } from "../terminal/xterm-ekrani.js";
import { kapakVarMi } from "./kayit.js";

export const stiller = ["/ucuncu-taraf/xterm/css/xterm.css", "/stil/terminal.css"];

export const kapakBaslat = (baglam) => terminalKapagi({ ...baglam, kapakVarMi, ekranKur: terminalEkraniKur });
