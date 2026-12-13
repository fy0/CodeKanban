import type { GlobalThemeOverrides } from 'naive-ui';
import type { ThemeSettings } from '@/stores/settings';
import { darkenColor, hexToRgba, isDarkHex, lightenColor, pickReadableTextColor } from './color';
import { createThemeSemanticPalette } from './themeSemanticPalette';

/**
 * 根据主题设置创建 Naive UI 全局主题覆盖配置
 * @param theme 主题设置
 * @param resolvedTextColor 解析后的文本颜色
 * @param inputBorderColor 输入框边框颜色
 * @param inputBorderHoverColor 输入框悬停边框颜色
 * @returns Naive UI 主题覆盖配置
 */
export function createThemeOverrides(
  theme: ThemeSettings,
  resolvedTextColor: string,
  inputBorderColor: string,
  inputBorderHoverColor: string,
  radius = 4
): GlobalThemeOverrides {
  const { primaryColor, bodyColor, surfaceColor } = theme;

  // 计算主色调的 hover 和 pressed 状态
  const primaryHover = lightenColor(primaryColor, 0.08);
  const primaryPressed = darkenColor(primaryColor, 0.12);

  const isDark = isDarkHex(bodyColor || '#ffffff');
  const palette = createThemeSemanticPalette(theme, resolvedTextColor);
  const normalizedRadius = Math.max(0, Math.round(Number.isFinite(radius) ? radius : 4));
  const controlRadius = Math.min(Math.round(normalizedRadius * 0.75), 8);
  const controlSmallRadius = Math.min(Math.round(normalizedRadius * 0.65), 6);
  const controlLargeRadius = Math.min(Math.round(normalizedRadius * 0.9), 10);
  const menuRadius = Math.min(Math.round(normalizedRadius * 0.9), 10);
  const cardRadius = Math.min(normalizedRadius, 12);
  const modalRadius = Math.min(Math.round(normalizedRadius * 1.25), 14);

  // 设置文字颜色（如果主题提供了 textColor 则使用，否则根据暗色/亮色自动设置）
  const primaryTextColor = resolvedTextColor;
  const secondaryTextColor = palette.textSecondary;
  const mutedTextColor = palette.textMuted;
  const statusHover = (color: string) =>
    isDark ? lightenColor(color, 0.08) : darkenColor(color, 0.06);
  const statusPressed = (color: string) =>
    isDark ? darkenColor(color, 0.08) : darkenColor(color, 0.12);
  const infoContrast = pickReadableTextColor(palette.info, '#1e1e1e', '#ffffff');
  const successContrast = pickReadableTextColor(palette.success, '#1e1e1e', '#ffffff');
  const warningContrast = palette.warningContrast;
  const errorContrast = pickReadableTextColor(palette.error, '#1e1e1e', '#ffffff');

  return {
    common: {
      // 基础颜色
      bodyColor,
      cardColor: surfaceColor,
      modalColor: palette.surfaceRaised,
      popoverColor: palette.surfaceRaised,
      tableColor: surfaceColor,
      tableHeaderColor: palette.surfaceSunken,
      tableColorHover: palette.surfaceHover,
      tableColorStriped: palette.surfaceSunken,
      actionColor: palette.surfaceSunken,
      hoverColor: palette.surfaceHover,
      pressedColor: palette.surfaceActive,
      inputColor: isDark ? palette.surfaceSunken : palette.surface,
      tagColor: palette.surfaceHover,

      // 主色调配置
      primaryColor,
      primaryColorHover: primaryHover,
      primaryColorPressed: primaryPressed,
      primaryColorSuppl: primaryHover,

      // 文本颜色配置
      textColorBase: primaryTextColor,
      textColor1: primaryTextColor,
      textColor2: secondaryTextColor,
      textColor3: mutedTextColor,
      placeholderColor: mutedTextColor,
      closeIconColor: secondaryTextColor,
      closeIconColorHover: primaryTextColor,

      // 边框颜色
      borderColor: palette.border,
      dividerColor: palette.border,

      // Tab 配置
      tabColor: palette.surface,

      // 字重配置（避免 Windows 中文环境下 500 触发 DirectWrite 伪粗体发糊）
      fontWeight: '400',
      fontWeightStrong: '600',

      // 圆角配置
      borderRadius: `${controlRadius}px`,
      borderRadiusSmall: `${controlSmallRadius}px`,

      // 功能色配置
      errorColor: palette.error,
      errorColorHover: statusHover(palette.error),
      errorColorPressed: statusPressed(palette.error),
      errorColorSuppl: statusHover(palette.error),
      warningColor: palette.warning,
      warningColorHover: statusHover(palette.warning),
      warningColorPressed: statusPressed(palette.warning),
      warningColorSuppl: statusHover(palette.warning),
      successColor: palette.success,
      successColorHover: statusHover(palette.success),
      successColorPressed: statusPressed(palette.success),
      successColorSuppl: statusHover(palette.success),
      infoColor: palette.info,
      infoColorHover: statusHover(palette.info),
      infoColorPressed: statusPressed(palette.info),
      infoColorSuppl: statusHover(palette.info),
    },
    Layout: {
      color: surfaceColor,
      siderColor: surfaceColor,
      headerColor: surfaceColor,
      footerColor: surfaceColor,
      textColor: primaryTextColor,
    },
    Input: {
      color: isDark ? palette.surfaceSunken : palette.surface,
      colorFocus: isDark ? palette.surfaceSunken : palette.surface,
      textColor: primaryTextColor,
      placeholderColor: mutedTextColor,
      border: `1px solid ${inputBorderColor}`,
      borderHover: `1px solid ${inputBorderHoverColor}`,
      borderFocus: `1px solid ${palette.focusRing}`,
      boxShadowFocus: `0 0 0 2px ${palette.accentSoft}`,
    },
    InputNumber: {
      color: isDark ? palette.surfaceSunken : palette.surface,
      colorFocus: isDark ? palette.surfaceSunken : palette.surface,
      textColor: primaryTextColor,
      border: `1px solid ${inputBorderColor}`,
      borderHover: `1px solid ${inputBorderHoverColor}`,
      borderFocus: `1px solid ${palette.focusRing}`,
    },
    Select: {
      peers: {
        InternalSelection: {
          color: isDark ? palette.surfaceSunken : palette.surface,
          colorActive: isDark ? palette.surfaceSunken : palette.surface,
          textColor: primaryTextColor,
          placeholderColor: mutedTextColor,
          border: `1px solid ${inputBorderColor}`,
          borderHover: `1px solid ${inputBorderHoverColor}`,
          borderActive: `1px solid ${palette.focusRing}`,
          borderFocus: `1px solid ${palette.focusRing}`,
          boxShadowActive: `0 0 0 2px ${palette.accentSoft}`,
          boxShadowFocus: `0 0 0 2px ${palette.accentSoft}`,
        },
        InternalSelectMenu: {
          color: palette.surfaceRaised,
          borderRadius: `${menuRadius}px`,
          optionTextColor: primaryTextColor,
          optionTextColorActive: primaryColor,
          optionColorActive: palette.accentSoft,
          optionColorPending: palette.surfaceHover,
        },
      },
    },
    Dropdown: {
      color: palette.surfaceRaised,
      borderRadius: `${menuRadius}px`,
      optionColorHover: palette.surfaceHover,
      optionTextColor: primaryTextColor,
      optionTextColorHover: primaryTextColor,
      dividerColor: palette.border,
    },
    Tag: {
      textColor: primaryTextColor,
      color: palette.surfaceHover,
      colorBordered: palette.surfaceHover,
      border: `1px solid ${palette.border}`,
      borderRadius: `${controlSmallRadius}px`,
    },
    Button: {
      fontWeight: '400',
      fontWeightStrong: '400',
      textColor: primaryTextColor,
      textColorText: primaryTextColor,
      textColorTextHover: primaryColor,
      textColorTextPressed: primaryPressed,
      textColorTextDisabled: mutedTextColor,
      colorPrimary: primaryColor,
      colorHoverPrimary: primaryHover,
      colorPressedPrimary: primaryPressed,
      colorFocusPrimary: primaryHover,
      colorDisabledPrimary: primaryColor,
      textColorPrimary: palette.accentContrast,
      textColorHoverPrimary: palette.accentContrast,
      textColorPressedPrimary: palette.accentContrast,
      textColorFocusPrimary: palette.accentContrast,
      textColorDisabledPrimary: palette.accentContrast,
      textColorInfo: infoContrast,
      textColorHoverInfo: infoContrast,
      textColorPressedInfo: infoContrast,
      textColorFocusInfo: infoContrast,
      textColorDisabledInfo: infoContrast,
      textColorSuccess: successContrast,
      textColorHoverSuccess: successContrast,
      textColorPressedSuccess: successContrast,
      textColorFocusSuccess: successContrast,
      textColorDisabledSuccess: successContrast,
      textColorWarning: warningContrast,
      textColorHoverWarning: warningContrast,
      textColorPressedWarning: warningContrast,
      textColorFocusWarning: warningContrast,
      textColorDisabledWarning: warningContrast,
      textColorError: errorContrast,
      textColorHoverError: errorContrast,
      textColorPressedError: errorContrast,
      textColorFocusError: errorContrast,
      textColorDisabledError: errorContrast,
      borderPrimary: `1px solid ${primaryColor}`,
      borderHoverPrimary: `1px solid ${primaryHover}`,
      borderPressedPrimary: `1px solid ${primaryPressed}`,
      borderFocusPrimary: `1px solid ${primaryHover}`,
      borderDisabledPrimary: `1px solid ${primaryColor}`,
      borderRadiusSmall: `${controlSmallRadius}px`,
      borderRadiusMedium: `${controlRadius}px`,
      borderRadiusLarge: `${controlLargeRadius}px`,
    },
    Scrollbar: {
      width: '6px',
      height: '6px',
      borderRadius: '999px',
      color: hexToRgba(primaryTextColor, 0.16),
      colorHover: hexToRgba(primaryTextColor, 0.28),
    },
    Card: {
      color: surfaceColor,
      textColor: primaryTextColor,
      titleTextColor: primaryTextColor,
      titleFontWeight: '600',
      borderColor: palette.border,
      borderRadius: `${cardRadius}px`,
    },
    Divider: {
      color: palette.border,
    },
    Popover: {
      color: palette.surfaceRaised,
      textColor: primaryTextColor,
      borderRadius: `${menuRadius}px`,
    },
    Modal: {
      color: palette.surfaceRaised,
      textColor: primaryTextColor,
      titleTextColor: primaryTextColor,
      titleFontWeight: '600',
      borderRadius: `${modalRadius}px`,
    },
    Dialog: {
      color: palette.surfaceRaised,
      textColor: primaryTextColor,
      titleTextColor: primaryTextColor,
      titleFontWeight: '600',
      closeIconColor: secondaryTextColor,
      closeIconColorHover: primaryTextColor,
      borderRadius: `${modalRadius}px`,
    },
    Tabs: {
      tabTextColorLine: secondaryTextColor,
      tabTextColorBar: secondaryTextColor,
      tabTextColorSegment: secondaryTextColor,
      tabTextColorCard: secondaryTextColor,
      tabTextColorActiveLine: primaryColor,
      tabTextColorActiveBar: primaryColor,
      tabTextColorActiveCard: primaryTextColor,
      tabTextColorHoverLine: primaryColor,
      tabTextColorHoverBar: primaryColor,
      tabTextColorHoverCard: primaryTextColor,
      tabColorSegment: palette.surfaceRaised,
      colorSegment: palette.surfaceSunken,
      tabBorderColor: palette.border,
    },
    Alert: {
      titleTextColor: primaryTextColor,
      contentTextColor: primaryTextColor,
      closeIconColor: secondaryTextColor,
      closeIconColorHover: primaryTextColor,
    },
    Drawer: {
      color: surfaceColor,
      textColor: primaryTextColor,
      titleTextColor: primaryTextColor,
      titleFontWeight: '600',
    },
  };
}
