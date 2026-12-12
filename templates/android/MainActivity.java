package local.lds.proef;

import android.app.Activity;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.graphics.Typeface;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;

/** Afgebakende UI-proef. Geen netwerk, opslagrechten of gebruikersaccount. */
public final class MainActivity extends Activity {
    private SharedPreferences state;
    private TextView value;
    private int count;

    private int dp(int n) { return Math.round(n * getResources().getDisplayMetrics().density); }

    private TextView text(String content, int size, int color, boolean emphasis) {
        TextView t = new TextView(this);
        t.setText(content);
        t.setTextSize(size);
        t.setTextColor(color);
        t.setGravity(Gravity.CENTER_HORIZONTAL);
        t.setTypeface(Typeface.DEFAULT, emphasis ? Typeface.BOLD : Typeface.NORMAL);
        t.setPadding(0,dp(6),0,dp(6));
        return t;
    }

    private Button button(String label, boolean main, View.OnClickListener action) {
        Button b = new Button(this);
        b.setText(label);
        b.setAllCaps(false);
        b.setTextSize(17);
        b.setBackgroundColor(main ? Color.rgb(9,106,84) : Color.rgb(223,237,233));
        b.setTextColor(main ? Color.WHITE : Color.rgb(15,70,62));
        b.setOnClickListener(action);
        LinearLayout.LayoutParams lp = new LinearLayout.LayoutParams(-1, dp(54));
        lp.setMargins(0,dp(12),0,0);
        b.setLayoutParams(lp);
        return b;
    }

    private void update(int n) {
        count = Math.max(0, Math.min(999, n));
        value.setText(Integer.toString(count));
        state.edit().putInt("aantal", count).apply();
    }

    @Override public void onCreate(Bundle saved) {
        super.onCreate(saved);
        state = getSharedPreferences("proef", MODE_PRIVATE);
        LinearLayout panel = new LinearLayout(this);
        panel.setBackgroundColor(Color.rgb(244,248,247));
        panel.setOrientation(LinearLayout.VERTICAL);
        panel.setGravity(Gravity.CENTER);
        panel.setPadding(dp(32),dp(26),dp(32),dp(26));
        int ink = Color.rgb(20,35,46);
        int green = Color.rgb(9,106,84);
        panel.addView(text("LEON  /  STUDIO", 14, green, true));
        panel.addView(text("Proefteller", 31, ink, true));
        value = text("", 63, green, true);
        value.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        panel.addView(value);
        panel.addView(button("Tel erbij", true, new View.OnClickListener() {
            @Override public void onClick(View v) { update(count + 1); }
        }));
        panel.addView(button("Terug naar nul", false, new View.OnClickListener() {
            @Override public void onClick(View v) { update(0); }
        }));
        String version = "";
        try {
            version = getPackageManager().getPackageInfo(getPackageName(), 0).versionName;
        } catch (android.content.pm.PackageManager.NameNotFoundException e) {
            finish();
            return;
        }
        panel.addView(text("Lokale proef  ·  " + version, 14, Color.rgb(70,87,94), false));
        setContentView(panel);
        update(state.getInt("aantal", 0));
    }
}
