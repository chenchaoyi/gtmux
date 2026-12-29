import fs from 'fs';
import path from 'path';

// Timing on a simulator can hide this race. Check the implementation CocoaPods
// actually compiles, so an unapplied patch or dependency upgrade cannot pass.
test('IPDIS-001 Photos waits for dismissal and image loading before returning to the composer', () => {
  const file = path.resolve(__dirname, '../../node_modules/react-native-image-picker/ios/ImagePickerManager.mm');
  const source = fs.readFileSync(file, 'utf8');
  const picker = source.split('- (void)picker:(PHPickerViewController *)picker didFinishPicking:')[1].split('\n@end')[0];
  const [before, after] = picker.split('dispatch_group_notify(completionGroup, dispatch_get_main_queue(), ^{');
  expect(before).not.toContain('self.callback(');
  expect(before).toMatch(/dispatch_group_enter\(completionGroup\);\s*\[picker dismissViewControllerAnimated:YES completion:\^\{\s*dispatch_group_leave\(completionGroup\);\s*\}\];/);
  expect(before).toMatch(/enumerateObjectsUsingBlock:[\s\S]*dispatch_group_enter\(completionGroup\);[\s\S]*loadFileRepresentationForTypeIdentifier:/);
  expect(after).toContain('@"didCancel"');
  expect(after).toContain('self.callback(@[response])');
});
