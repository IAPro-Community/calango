// Calango UI kit (issue #180, extracted to a shared package in #175/#204). It has no
// dependency on Electron or the daemon, so the desktop renderer and the web app render the
// same components over the same tokens. The desktop still imports it through the "@" alias.
export { BrandMark, type BrandMarkProps } from './components/brand-mark';
export { ApprovalCard, type ApprovalCardProps, type ApprovalState } from './components/ui/approval-card';
export { Badge, type BadgeProps, badgeVariants } from './components/ui/badge';
export { Button, type ButtonProps, buttonVariants } from './components/ui/button';
export { Card, type CardProps } from './components/ui/card';
export { Field, type FieldProps, Input, Select, Textarea } from './components/ui/field';
export { NavItem, type NavItemProps } from './components/ui/nav-item';
export { type NodeKind, NodePill, type NodePillProps, type NodeState } from './components/ui/node-pill';
export { PageHeader, type PageHeaderProps } from './components/ui/page-header';
export { StatCard, type StatCardProps } from './components/ui/stat-card';
export {
  initTheme,
  resolveTheme,
  setThemePreference,
  type Theme,
  type ThemePreference,
  useThemePreference,
} from './theme';
export { formatMicroUSD } from './format-cost';
export { cn } from './utils';
