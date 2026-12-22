import type { BrowserPage, BrowserSettings, SearchEngine } from "./api";
export declare const BUILTIN_SEARCH_ENGINES: readonly SearchEngine[];
/** 修饰键位（同 CDP：Alt 1 · Ctrl 2 · Meta 4 · Shift 8）。 */
export declare const MODIFIER: {
    readonly alt: 1;
    readonly ctrl: 2;
    readonly meta: 4;
    readonly shift: 8;
};
/** 地址栏里那一串：http(s) 去掉协议，其余原样。 */
export declare function displayUrl(url: string): string;
export declare function hostOf(url: string): string;
/** 网站（可注册域名）：去掉端口与 www.，两级的国家后缀（com.cn）多留一段。真后端按公共后缀表算。 */
export declare function siteOf(url: string): string;
/** 所有搜索引擎（内置的在前）与默认的那个（找不到回落到第一个）。 */
export declare function searchEnginesOf(settings: BrowserSettings): readonly SearchEngine[];
export declare function currentSearchEngine(settings: BrowserSettings): SearchEngine;
/** 拿搜索词换出网址（%s 换成编码过的词；模板里没有 %s 就接在后面）。 */
export declare function searchUrl(engine: SearchEngine, query: string): string;
/** 标签上显示的名字。 */
export declare function pageTitle(page: Pick<BrowserPage, "url" | "title">): string;
