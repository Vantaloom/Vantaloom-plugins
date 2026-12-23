export interface NumberRules {
    min?: number;
    max?: number;
    allowDecimal?: boolean;
    allowEmpty?: boolean;
}
/** 框里的字是哪个数：清空且允许清空时是 null，不合格（不是数、超界、不该有小数）是 NaN。 */
export declare function parseNumberText(text: string, { min, max, allowDecimal, allowEmpty }: NumberRules): number | null;
/** 数值写成框里的字，不足 minDigits 位的前面补零。没有数值就是空的。 */
export declare function formatNumberText(value: number | null, minDigits?: number): string;
/** 按一次上、下方向键之后的数，停在范围的两头。框里不是数时从范围里离 0 最近的数开始。 */
export declare function stepNumber(text: string, delta: number, { min, max }: NumberRules): number;
