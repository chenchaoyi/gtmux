#import <React/RCTBridgeModule.h>
#import <React/RCTEventEmitter.h>
#import <UIKit/UIKit.h>

#if __has_include(<UIKit/UIHingeInteraction.h>)
#import <UIKit/UIHingeInteraction.h>
#define GTMUX_HAS_UIHINGE_SDK 1
#else
#define GTMUX_HAS_UIHINGE_SDK 0
#endif

static NSString *const kGtmuxHingeChangeEvent = @"gtmuxHingeChange";

static NSDictionary *GtmuxUnavailableHingePayload(void) {
  return @{
    @"available": @NO,
    @"status": @"unknown",
    @"angle": [NSNull null],
  };
}

@interface GtmuxHinge : RCTEventEmitter
@end

@implementation GtmuxHinge {
  BOOL _hasListeners;
  NSDictionary *_lastPayload;
#if GTMUX_HAS_UIHINGE_SDK
  id _interaction;
  __weak UIView *_attachedView;
  id<NSObject> _keyWindowObserver;
  id<NSObject> _activeObserver;
#endif
}

RCT_EXPORT_MODULE();

+ (BOOL)requiresMainQueueSetup {
  return NO;
}

- (instancetype)init {
  if ((self = [super init])) {
    _lastPayload = GtmuxUnavailableHingePayload();
  }
  return self;
}

- (NSArray<NSString *> *)supportedEvents {
  return @[kGtmuxHingeChangeEvent];
}

- (void)startObserving {
  dispatch_async(dispatch_get_main_queue(), ^{
    self->_hasListeners = YES;
    [self attachIfNeeded];
  });
}

- (void)stopObserving {
  dispatch_async(dispatch_get_main_queue(), ^{
    self->_hasListeners = NO;
    [self detachInteraction];
  });
}

- (void)invalidate {
  dispatch_async(dispatch_get_main_queue(), ^{
    self->_hasListeners = NO;
    [self detachInteraction];
  });
  [super invalidate];
}

RCT_EXPORT_METHOD(currentHingeState:(RCTPromiseResolveBlock)resolve
                  rejecter:(RCTPromiseRejectBlock)reject) {
  dispatch_async(dispatch_get_main_queue(), ^{
    [self attachIfNeeded];
    resolve(self->_lastPayload ?: GtmuxUnavailableHingePayload());
  });
}

- (void)publishPayload:(NSDictionary *)payload {
  if ([_lastPayload isEqualToDictionary:payload]) {
    return;
  }
  _lastPayload = [payload copy];
  if (_hasListeners) {
    [self sendEventWithName:kGtmuxHingeChangeEvent body:_lastPayload];
  }
}

- (void)attachIfNeeded {
#if GTMUX_HAS_UIHINGE_SDK
  if (@available(iOS 27.1, *)) {
    if (!_keyWindowObserver) {
      __weak typeof(self) weakSelf = self;
      _keyWindowObserver = [[NSNotificationCenter defaultCenter]
          addObserverForName:UIWindowDidBecomeKeyNotification
                      object:nil
                       queue:[NSOperationQueue mainQueue]
                  usingBlock:^(__unused NSNotification *note) {
                    [weakSelf attachToCurrentRootView];
                  }];
    }
    if (!_activeObserver) {
      __weak typeof(self) weakSelf = self;
      _activeObserver = [[NSNotificationCenter defaultCenter]
          addObserverForName:UIApplicationDidBecomeActiveNotification
                      object:nil
                       queue:[NSOperationQueue mainQueue]
                  usingBlock:^(__unused NSNotification *note) {
                    [weakSelf attachToCurrentRootView];
                  }];
    }
    [self attachToCurrentRootView];
  }
#endif
}

- (void)detachInteraction {
#if GTMUX_HAS_UIHINGE_SDK
  if (_keyWindowObserver) {
    [[NSNotificationCenter defaultCenter] removeObserver:_keyWindowObserver];
    _keyWindowObserver = nil;
  }
  if (_activeObserver) {
    [[NSNotificationCenter defaultCenter] removeObserver:_activeObserver];
    _activeObserver = nil;
  }
  if (@available(iOS 27.1, *)) {
    if (_attachedView && _interaction) {
      [_attachedView removeInteraction:(UIHingeInteraction *)_interaction];
    }
    _interaction = nil;
    _attachedView = nil;
  }
#endif
}

#if GTMUX_HAS_UIHINGE_SDK
- (nullable UIView *)activeRootView {
  for (UIScene *scene in UIApplication.sharedApplication.connectedScenes) {
    if (![scene isKindOfClass:[UIWindowScene class]]) {
      continue;
    }
    UIWindowScene *windowScene = (UIWindowScene *)scene;
    for (UIWindow *window in windowScene.windows) {
      if (window.isKeyWindow && window.rootViewController.view) {
        return window.rootViewController.view;
      }
    }
  }
  for (UIScene *scene in UIApplication.sharedApplication.connectedScenes) {
    if (![scene isKindOfClass:[UIWindowScene class]]) {
      continue;
    }
    UIWindowScene *windowScene = (UIWindowScene *)scene;
    UIView *view = windowScene.windows.firstObject.rootViewController.view;
    if (view) {
      return view;
    }
  }
  return nil;
}

static NSString *GtmuxHingeStatusName(UIHingeStatus status) API_AVAILABLE(ios(27.1)) {
  switch (status) {
    case UIHingeStatusClosed:
      return @"closed";
    case UIHingeStatusPartiallyOpen:
      return @"partiallyOpen";
    case UIHingeStatusFullyOpen:
      return @"fullyOpen";
    case UIHingeStatusUnknown:
    default:
      return @"unknown";
  }
}

- (void)attachToCurrentRootView API_AVAILABLE(ios(27.1)) {
  UIView *rootView = [self activeRootView];
  if (!rootView) {
    return;
  }
  if (_attachedView == rootView && _interaction != nil) {
    return;
  }
  if (_attachedView && _interaction) {
    [_attachedView removeInteraction:(UIHingeInteraction *)_interaction];
  }
  __weak typeof(self) weakSelf = self;
  UIHingeInteraction *interaction = [[UIHingeInteraction alloc]
      initWithUpdateHandler:^(__unused UIHingeInteraction *hingeInteraction,
                              UIHingeInteractionUpdate *update) {
        GtmuxHinge *strongSelf = weakSelf;
        if (!strongSelf) {
          return;
        }
        UIHinge *hinge = update.hinge;
        if (!hinge) {
          [strongSelf publishPayload:GtmuxUnavailableHingePayload()];
          return;
        }
        NSNumber *angleValue = isfinite(hinge.angle) ? @(hinge.angle) : nil;
        [strongSelf publishPayload:@{
          @"available": @YES,
          @"status": GtmuxHingeStatusName(hinge.status),
          @"angle": angleValue ?: [NSNull null],
        }];
      }];
  [rootView addInteraction:interaction];
  _interaction = interaction;
  _attachedView = rootView;
}
#endif

@end
