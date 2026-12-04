import React from 'react';
import {StyleSheet, Text, TouchableOpacity, View} from 'react-native';
import {Diag} from '../diag';
import type {Lang} from '../i18n';
import type {Palette} from './theme';

interface Props {
  name: string;
  pal: Palette;
  lang: Lang;
  resetKey?: string;
  children: React.ReactNode;
}

interface State {
  error: Error | null;
  retryCount: number;
}

export class ScreenErrorBoundary extends React.Component<Props, State> {
  state: State = {error: null, retryCount: 0};

  static getDerivedStateFromError(error: Error): Partial<State> {
    return {error};
  }

  componentDidCatch(error: Error) {
    Diag.warn('ui.render.crash', `screen render failed: ${this.props.name}`, {
      screen: this.props.name,
      message: error?.message ?? String(error),
    });
  }

  componentDidUpdate(prevProps: Props) {
    if (this.state.error && prevProps.resetKey !== this.props.resetKey) {
      this.setState({error: null});
    }
  }

  private handleReload = () => {
    this.setState(prev => ({error: null, retryCount: prev.retryCount + 1}));
  };

  render() {
    const {error, retryCount} = this.state;
    const {pal, lang, children} = this.props;
    if (!error) {
      return <React.Fragment key={retryCount}>{children}</React.Fragment>;
    }
    const zh = lang === 'zh';
    return (
      <View testID="screen-error-fallback" style={[styles.wrap, {backgroundColor: pal.bg}]}>
        <View style={[styles.card, {backgroundColor: pal.surface, borderColor: pal.divider}]}>
          <Text style={[styles.title, {color: pal.fg}]}>
            {zh ? '页面渲染出现异常' : 'Something went wrong displaying this session'}
          </Text>
          <Text style={[styles.body, {color: pal.fg2}]} numberOfLines={3}>
            {zh
              ? '已阻止应用闪退，并记录到本机诊断日志。你可以尝试重新加载此视图。'
              : 'The crash was contained and recorded in local diagnostics. Try reloading this view.'}
          </Text>
          <TouchableOpacity
            testID="screen-error-reload"
            accessibilityRole="button"
            activeOpacity={0.7}
            onPress={this.handleReload}
            style={[styles.btn, {borderColor: pal.divider, backgroundColor: pal.bg}]}>
            <Text style={[styles.btnText, {color: pal.fg}]}>
              {zh ? '重新加载' : 'Reload view'}
            </Text>
          </TouchableOpacity>
        </View>
      </View>
    );
  }
}

const styles = StyleSheet.create({
  wrap: {flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24},
  card: {width: '100%', maxWidth: 360, borderRadius: 14, borderWidth: StyleSheet.hairlineWidth, padding: 20, gap: 10},
  title: {fontSize: 16, fontWeight: '700'},
  body: {fontSize: 13, lineHeight: 19},
  btn: {alignSelf: 'flex-start', marginTop: 4, borderRadius: 9, borderWidth: StyleSheet.hairlineWidth, paddingHorizontal: 14, paddingVertical: 8},
  btnText: {fontSize: 13.5, fontWeight: '600'},
});
