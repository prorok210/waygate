export interface CommandPaletteEntity {
  id: string;
  group: 'Nodes' | 'Gateways' | 'Chains' | 'Users' | 'Subscriptions' | 'Alerts';
  title: string;
  subtitle?: string;
  to: string;
}

export interface CommandPaletteAction {
  id: string;
  label: string;
  subtitle?: string;
  onSelect: () => void;
}
