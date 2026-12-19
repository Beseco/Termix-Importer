import {Component, ReactNode} from 'react'
import {Button, MessageBar, MessageBarActions, MessageBarBody, MessageBarTitle} from '@fluentui/react-components'

/** Keeps the window usable when a page crashes and shows what happened. */
export default class ErrorBoundary extends Component<{ children: ReactNode }, { error: Error | null }> {
    state = {error: null as Error | null}

    static getDerivedStateFromError(error: Error) {
        return {error}
    }

    render() {
        if (!this.state.error) return this.props.children
        return (
            <div style={{padding: 28}}>
                <MessageBar intent="error" layout="multiline">
                    <MessageBarBody>
                        <MessageBarTitle>Diese Seite konnte nicht angezeigt werden</MessageBarTitle>
                        <pre style={{whiteSpace: 'pre-wrap', margin: '8px 0 0 0'}}>
                            {this.state.error.message}{'\n'}{this.state.error.stack?.split('\n').slice(0, 6).join('\n')}
                        </pre>
                    </MessageBarBody>
                    <MessageBarActions>
                        <Button onClick={() => this.setState({error: null})}>Erneut versuchen</Button>
                    </MessageBarActions>
                </MessageBar>
            </div>
        )
    }
}
