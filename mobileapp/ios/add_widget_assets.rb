# Adds GtmuxWidget/Assets.xcassets (holding BrandIcon and all UsageAgent-* icons)
# to both GtmuxWidget and GtmuxNotificationService extension targets' resources.
# Idempotent — safe to re-run.
require 'xcodeproj'

project = Xcodeproj::Project.open('GtmuxMobile.xcodeproj')
widget = project.targets.find { |t| t.name == 'GtmuxWidget' }
raise 'GtmuxWidget target not found — run add_widget_target.rb first' unless widget

widget_group = project.main_group.find_subpath('GtmuxWidget', true)
existing = widget_group.files.find { |f| f.path == 'Assets.xcassets' }
ref = existing || widget_group.new_reference('Assets.xcassets')

changed = false
%w[GtmuxWidget GtmuxNotificationService].each do |name|
  target = project.targets.find { |t| t.name == name }
  next unless target
  already = target.resources_build_phase.files.any? { |bf| bf.file_ref == ref }
  if already
    puts "Assets.xcassets already in #{name} resources"
  else
    target.resources_build_phase.add_file_reference(ref, true)
    changed = true
    puts "OK: added Assets.xcassets to #{name} resources"
  end
end

project.save if changed
