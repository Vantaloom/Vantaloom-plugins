/** 行尾的「最后活跃」：刚刚 / 5 分钟 / 3 小时 / 2 天。 */
export declare function formatAgo(minutesAgo: number): string;
/** 「今天 / 昨天 / 本周 / 更早」——按日期分类用。 */
export declare function dateBucket(minutesAgo: number): string;
